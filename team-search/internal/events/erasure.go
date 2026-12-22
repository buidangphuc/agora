package events

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/consume"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/kafkax"

	eventsv1 "github.com/buidangphuc/team-search/generated/platform/events/v1"
	identityv1 "github.com/buidangphuc/team-search/generated/platform/identity/v1"
)

const userErasedType = "platform.identity.v1.UserErased"

type UserEraser interface {
	DeleteByUser(ctx context.Context, userID string) (int64, error)
}

func NewErasureHandler(store UserEraser, topic string, fp *kafkax.Fingerprinter, logger *slog.Logger) consume.Handler {
	return func(ctx context.Context, rec consume.Record) error {
		var env eventsv1.EventEnvelope
		if err := proto.Unmarshal(rec.Value, &env); err != nil {
			return consume.Permanent(fmt.Errorf("unmarshal envelope: %w", err))
		}
		if env.GetType() != userErasedType || rec.Topic != topic {
			return nil
		}
		var erased identityv1.UserErased
		if err := proto.Unmarshal(env.GetPayload(), &erased); err != nil {
			return consume.Permanent(fmt.Errorf("unmarshal UserErased: %w", err))
		}
		id := erased.GetUserId()
		if id == "" {
			return consume.Permanent(errors.New("UserErased has no user id"))
		}
		rows, err := store.DeleteByUser(ctx, id)
		if err != nil {
			return fmt.Errorf("delete saved searches of erased user: %w", err)
		}
		attrs := []any{"rows", rows}
		if fp != nil {
			attrs = append(attrs, "user_fp", fp.Of([]byte(id)))
		}
		logger.InfoContext(ctx, "user erased", attrs...)
		return nil
	}
}
