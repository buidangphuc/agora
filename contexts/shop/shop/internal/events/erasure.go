package events

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"google.golang.org/protobuf/proto"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"
)

const (
	userErasedType = "platform.identity.v1.UserErased"

	SecondPassMargin = 5 * time.Minute
	retention        = 14 * 24 * time.Hour
	deletionBatch    = 50
	firstBackoff     = 30 * time.Second
	maxBackoff       = time.Hour
)

type ErasureStore interface {
	Erase(ctx context.Context, eventID, ownerID string) error
}

type ErasureConsumer struct{ store ErasureStore }

func NewErasureConsumer(store ErasureStore) *ErasureConsumer { return &ErasureConsumer{store: store} }

func unreadable(format string, args ...any) error {
	return consume.Permanent(fmt.Errorf("erasure: "+format, args...))
}

func (c *ErasureConsumer) Handle(ctx context.Context, rec consume.Record) error {
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(rec.Value, &env); err != nil {
		return unreadable("unmarshal envelope: %w", err)
	}
	if env.GetType() != userErasedType {
		return nil
	}
	var ev identityv1.UserErased
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		return unreadable("unmarshal UserErased: %w", err)
	}
	user := ev.GetUserId()
	if user == "" || env.GetEventId() == "" || strings.ContainsRune(user+env.GetEventId(), 0) {
		return unreadable("missing or malformed user id or event id")
	}
	return c.store.Erase(ctx, env.GetEventId(), user)
}

type ImageDeletion struct {
	ShopID       string
	CreatedAt    time.Time
	SecondPassAt time.Time
	Attempts     int
}

type ImageStore interface {
	DueImageDeletions(ctx context.Context, at time.Time, limit int) ([]ImageDeletion, error)
	RetryImageDeletion(ctx context.Context, shopID string, next time.Time) error
	ScheduleImageDeletion(ctx context.Context, shopID string, next time.Time) error
	DeleteImageDeletion(ctx context.Context, shopID string) error
	PurgeErasedOwners(ctx context.Context, before time.Time) (int, error)
	PurgeProcessedEvents(ctx context.Context, before time.Time) (int, error)
}

type Objects interface {
	DeletePrefix(ctx context.Context, prefix string) error
}

type ImageWorker struct {
	store   ImageStore
	objects Objects
	logger  *slog.Logger
}

func NewImageWorker(store ImageStore, objects Objects, logger *slog.Logger) *ImageWorker {
	return &ImageWorker{store: store, objects: objects, logger: logger}
}

func (w *ImageWorker) RunOnce(ctx context.Context, now time.Time) error {
	due, err := w.store.DueImageDeletions(ctx, now, deletionBatch)
	if err != nil {
		return err
	}
	var errs []error
	for _, d := range due {
		errs = append(errs, w.delete(ctx, d, now))
	}
	_, hashErr := w.store.PurgeErasedOwners(ctx, now.Add(-retention))
	_, eventErr := w.store.PurgeProcessedEvents(ctx, now.Add(-retention))
	return errors.Join(append(errs, hashErr, eventErr)...)
}

func (w *ImageWorker) delete(ctx context.Context, d ImageDeletion, now time.Time) error {
	if err := w.objects.DeletePrefix(ctx, d.ShopID+"/"); err != nil {
		w.logger.WarnContext(ctx, "shop image deletion failed", "key_fp", logx.PrincipalFP(d.ShopID), "attempts", d.Attempts+1)
		return errors.Join(fmt.Errorf("delete shop images: %w", err),
			w.store.RetryImageDeletion(ctx, d.ShopID, now.Add(backoff(d.Attempts))))
	}
	if last := d.SecondPassAt.Add(SecondPassMargin); now.Before(last) {
		return w.store.ScheduleImageDeletion(ctx, d.ShopID, last)
	}
	return w.store.DeleteImageDeletion(ctx, d.ShopID)
}

func backoff(attempts int) time.Duration {
	return min(firstBackoff<<min(attempts, 10), maxBackoff)
}
