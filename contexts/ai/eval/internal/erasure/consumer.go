package erasure

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/metrics"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

const userErasedType = "platform.identity.v1.UserErased"

type Config struct {
	Pool        *pgxpool.Pool
	Scores      langfuse.API
	UserHMACKey string
	Metrics     *metrics.Metrics
}

type Consumer struct{ cfg Config }

func New(cfg Config) *Consumer { return &Consumer{cfg: cfg} }

func decode(b []byte) (string, *identityv1.UserErased, error) {
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(b, &env); err != nil {
		return "", nil, fmt.Errorf("unmarshal envelope: %w", err)
	}
	if env.GetType() != userErasedType {
		return "", nil, nil
	}
	var ev identityv1.UserErased
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		return "", nil, fmt.Errorf("unmarshal UserErased: %w", err)
	}
	if env.GetEventId() == "" {
		return "", nil, errors.New("UserErased has no event id")
	}
	if ev.GetUserId() == "" {
		return "", nil, errors.New("UserErased has no user id")
	}
	return env.GetEventId(), &ev, nil
}

func (c *Consumer) Handle(ctx context.Context, rec consume.Record) error {
	eventID, ev, err := decode(rec.Value)
	if err != nil {
		c.cfg.Metrics.ErasureMalformed()
		return consume.Permanent(err)
	}
	if ev == nil {
		return nil
	}
	return c.erase(ctx, eventID, ev.GetUserId(), ev.GetRoles())
}
