package events

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/consume"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

const (
	disputeResolvedType = "platform.engagement.v1.DisputeResolved"
	disputeConsumerName = "order.dispute"
	disputeRefundAction = auditx.ActionReturnDisputeRefund
)

type DisputeReturnStore interface {
	GetReturn(ctx context.Context, id string) (store.OrderReturn, error)
	RuleReturn(ctx context.Context, r store.Ruling, now time.Time) (store.OrderReturn, bool, error)
	OrderCancelledOf(ctx context.Context, returnID string) (bool, error)
}

type DisputeHandler struct {
	returns DisputeReturnStore
	gate    *auditx.Gate
	db      DB
	logger  *slog.Logger
}

func NewDisputeHandler(returns DisputeReturnStore, gate *auditx.Gate, db DB, logger *slog.Logger) (*DisputeHandler, error) {
	if gate == nil {
		return nil, errors.New("dispute handler: audit gate is required")
	}
	if logger == nil {
		logger = slog.Default()
	}
	return &DisputeHandler{returns: returns, gate: gate, db: db, logger: logger}, nil
}

func (h *DisputeHandler) Handle(ctx context.Context, rec consume.Record) error {
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(rec.Value, &env); err != nil {
		return permanent("unmarshal envelope: %v", err)
	}
	if env.GetType() != disputeResolvedType {
		return nil
	}
	if env.GetEventId() == "" {
		return permanent("envelope missing event_id")
	}
	already, err := dedupe.Processed(ctx, h.db, disputeConsumerName, env.GetEventId())
	if err != nil {
		return err
	}
	if already {
		return nil
	}

	var ev engagementv1.DisputeResolved
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		return permanent("unmarshal DisputeResolved: %v", err)
	}
	if ev.GetStatus() != engagementv1.DisputeStatus_DISPUTE_STATUS_RESOLVED ||
		ev.GetRuling() != engagementv1.DisputeRuling_DISPUTE_RULING_BUYER_FAVOUR ||
		ev.GetReturnId() == "" {
		return nil
	}
	if ev.GetResolverId() == "" {
		return permanent("DisputeResolved missing resolver_id")
	}

	if err := h.apply(ctx, &ev); err != nil {
		return err
	}
	if _, err := dedupe.Seen(ctx, h.db, disputeConsumerName, env.GetEventId()); err != nil {
		return err
	}
	return nil
}

func (h *DisputeHandler) apply(ctx context.Context, ev *engagementv1.DisputeResolved) error {
	id := ev.GetReturnId()
	ret, err := h.returns.GetReturn(ctx, id)
	if errors.Is(err, store.ErrReturnNotFound) {
		return permanent("return %q not found", id)
	}
	if err != nil {
		return fmt.Errorf("get return %q: %w", id, err)
	}
	if ret.OrderID != ev.GetOrderId() {
		return permanent("return %q belongs to order %q, not %q", id, ret.OrderID, ev.GetOrderId())
	}
	if ret.Status == store.ReturnStatusRefundDecided {
		return nil
	}
	cancelled, err := h.returns.OrderCancelledOf(ctx, id)
	if err != nil {
		return fmt.Errorf("read the order of return %q: %w", id, err)
	}
	if cancelled {
		h.warnCancelled(ctx, id)
		return nil
	}

	return h.gate.Do(ctx, auditx.Event{
		ActorID:    ev.GetResolverId(),
		Action:     disputeRefundAction,
		TargetType: auditx.TargetReturnRequest,
		TargetID:   id,
		Metadata: map[string]string{
			"order_id":    ret.OrderID,
			"dispute_id":  ev.GetDisputeId(),
			"ruling":      ev.GetRuling().String(),
			"from_status": orderv1.ReturnStatus(ret.Status).String(),
		},
	}, func(ctx context.Context) error {
		return h.change(ctx, id, store.Ruling{
			DisputeNews: store.DisputeNews{DisputeID: ev.GetDisputeId(), OrderID: ret.OrderID, ReturnID: id, At: time.Now()},
			End:         store.HoldRuledForBuyer,
			Whole:       true,
		})
	})
}

func (h *DisputeHandler) change(ctx context.Context, id string, ruling store.Ruling) error {
	_, _, err := h.returns.RuleReturn(ctx, ruling, time.Now())
	switch {
	case err == nil:
		return nil
	case errors.Is(err, store.ErrOrderCancelled):
		h.warnCancelled(ctx, id)
		return nil
	case errors.Is(err, store.ErrNoReturnableRemainder):
		return permanent("return %q does not fit the order remainder: %v", id, err)
	case errors.Is(err, store.ErrRulingWaits):
		return permanent("the ruling on return %q waits: %v", id, err)
	case errors.Is(err, store.ErrReturnNotFound):
		return permanent("return %q not found", id)
	}
	return fmt.Errorf("decide return %q: %w", id, err)
}

func (h *DisputeHandler) warnCancelled(ctx context.Context, id string) {
	h.logger.WarnContext(ctx, "ruling on a return of a cancelled order has no effect", "return_id", id)
}
