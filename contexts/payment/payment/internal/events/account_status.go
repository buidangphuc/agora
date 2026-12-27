package events

import (
	"context"
	"fmt"
	"log/slog"
	"strings"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"

	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

const (
	AccountStatusGroup = "payment.account-status"
	AccountStatusDLQ   = "identity.events.payment-status.dlq"

	identityTopic         = "identity.events"
	userStatusChangedType = "platform.identity.v1.UserStatusChanged"
	userStatusPrefix      = "USER_STATUS_"
)

func NewAccountStatusClient(c config.Kafka) (*kgo.Client, error) {
	return kafkax.NewConsumerClient(c, AccountStatusGroup, []string{identityTopic},
		kgo.ConsumeResetOffset(kgo.NewOffset().AtStart()), kgo.AllowAutoTopicCreation())
}

type AccountStatusStore interface {
	ApplyAccountStatus(ctx context.Context, userID, status string, changedAt time.Time) error
	DeleteAccountStatus(ctx context.Context, userID string) error
}

type AccountStatusHandler struct {
	store  AccountStatusStore
	logger *slog.Logger
}

func NewAccountStatusHandler(store AccountStatusStore, logger *slog.Logger) *AccountStatusHandler {
	if logger == nil {
		logger = slog.Default()
	}
	return &AccountStatusHandler{store: store, logger: logger}
}

func (h *AccountStatusHandler) Handle(ctx context.Context, rec consume.Record) error {
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(rec.Value, &env); err != nil {
		return permanent("unmarshal envelope: %v", err)
	}
	switch env.GetType() {
	case userStatusChangedType:
		return h.apply(ctx, env.GetPayload())
	case userErasedType:
		return h.erase(ctx, env.GetPayload())
	}
	return nil
}

func (h *AccountStatusHandler) apply(ctx context.Context, payload []byte) error {
	var ev identityv1.UserStatusChanged
	if err := proto.Unmarshal(payload, &ev); err != nil {
		return permanent("unmarshal UserStatusChanged: %v", err)
	}
	if ev.GetUserId() == "" || ev.GetChangedAt() == nil {
		return permanent("UserStatusChanged without user_id or changed_at")
	}
	name, known := identityv1.UserStatus_name[int32(ev.GetStatus())]
	if !known || ev.GetStatus() == identityv1.UserStatus_USER_STATUS_UNSPECIFIED {
		return nil
	}
	status := strings.ToLower(strings.TrimPrefix(name, userStatusPrefix))
	if err := h.store.ApplyAccountStatus(ctx, ev.GetUserId(), status, ev.GetChangedAt().AsTime()); err != nil {
		return fmt.Errorf("apply account status: %w", err)
	}
	h.logger.DebugContext(ctx, "user status event applied", "key_fp", logx.PrincipalFP(ev.GetUserId()), "status", status)
	return nil
}

func (h *AccountStatusHandler) erase(ctx context.Context, payload []byte) error {
	var ev identityv1.UserErased
	if err := proto.Unmarshal(payload, &ev); err != nil {
		return permanent("unmarshal UserErased: %v", err)
	}
	if ev.GetUserId() == "" {
		return permanent("UserErased missing user_id")
	}
	if err := h.store.DeleteAccountStatus(ctx, ev.GetUserId()); err != nil {
		return fmt.Errorf("delete account status: %w", err)
	}
	return nil
}
