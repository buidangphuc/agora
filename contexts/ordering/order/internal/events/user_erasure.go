package events

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

const (
	userErasedType        = "platform.identity.v1.UserErased"
	userStatusChangedType = "platform.identity.v1.UserStatusChanged"
)

type IdentityStore interface {
	EraseUser(ctx context.Context, userID string) error
	SetSellerBanned(ctx context.Context, sellerID string, banned bool, changedAt time.Time) error
}

type ErasureConsumer struct {
	store  IdentityStore
	logger *slog.Logger
}

func NewErasureConsumer(store IdentityStore, logger *slog.Logger) *ErasureConsumer {
	if logger == nil {
		logger = slog.Default()
	}
	return &ErasureConsumer{store: store, logger: logger}
}

func (c *ErasureConsumer) Handle(ctx context.Context, rec consume.Record) error {
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(rec.Value, &env); err != nil {
		return permanent("unmarshal envelope: %v", err)
	}
	switch env.GetType() {
	case userErasedType:
		return c.eraseUser(ctx, &env)
	case userStatusChangedType:
		return c.storeStatus(ctx, &env)
	}
	return nil
}

func (c *ErasureConsumer) storeStatus(ctx context.Context, env *eventsv1.EventEnvelope) error {
	var ev identityv1.UserStatusChanged
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		return permanent("unmarshal UserStatusChanged: %v", err)
	}
	if ev.GetUserId() == "" {
		return permanent("UserStatusChanged missing user_id")
	}
	if err := ev.GetChangedAt().CheckValid(); err != nil {
		return permanent("UserStatusChanged changed_at: %v", err)
	}
	banned := false
	switch ev.GetStatus() {
	case identityv1.UserStatus_USER_STATUS_BANNED:
		banned = true
	case identityv1.UserStatus_USER_STATUS_ACTIVE,
		identityv1.UserStatus_USER_STATUS_RESTRICTED,
		identityv1.UserStatus_USER_STATUS_SUSPENDED:
	default:
		return permanent("UserStatusChanged has unsupported status %d", ev.GetStatus())
	}
	if err := c.store.SetSellerBanned(ctx, ev.GetUserId(), banned, ev.GetChangedAt().AsTime()); err != nil {
		return fmt.Errorf("store user status: %w", err)
	}
	c.logger.InfoContext(ctx, "user status stored", "event_id", env.GetEventId(), "banned", banned)
	return nil
}

func (c *ErasureConsumer) eraseUser(ctx context.Context, env *eventsv1.EventEnvelope) error {
	var ev identityv1.UserErased
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		return permanent("unmarshal UserErased: %v", err)
	}
	if ev.GetUserId() == "" {
		return permanent("UserErased missing user_id")
	}
	if err := c.store.EraseUser(ctx, ev.GetUserId()); err != nil {
		return fmt.Errorf("erase user: %w", err)
	}
	c.logger.InfoContext(ctx, "user erasure applied", "event_id", env.GetEventId())
	return nil
}
