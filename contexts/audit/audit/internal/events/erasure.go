package events

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

const userErasedType = "platform.identity.v1.UserErased"

type NoteEraser interface {
	EraseNotes(ctx context.Context, userID string) (int64, error)
}

type ErasureConsumer struct {
	store  NoteEraser
	logger *slog.Logger
}

func NewErasureConsumer(store NoteEraser, logger *slog.Logger) *ErasureConsumer {
	if logger == nil {
		logger = slog.Default()
	}
	return &ErasureConsumer{store: store, logger: logger}
}

func (c *ErasureConsumer) Handle(ctx context.Context, rec consume.Record) error {
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(rec.Value, &env); err != nil {
		return consume.Permanent(fmt.Errorf("unmarshal envelope: %w", err))
	}
	if env.GetType() != userErasedType {
		return nil
	}
	var ev identityv1.UserErased
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		return consume.Permanent(fmt.Errorf("unmarshal UserErased: %w", err))
	}
	if ev.GetUserId() == "" {
		return consume.Permanent(errors.New("UserErased has no user_id"))
	}
	n, err := c.store.EraseNotes(ctx, ev.GetUserId())
	if err != nil {
		return fmt.Errorf("erase audit notes: %w", err)
	}
	c.logger.InfoContext(ctx, "audit notes erased", "key_fp", logx.PrincipalFP(ev.GetUserId()), "events", n)
	return nil
}
