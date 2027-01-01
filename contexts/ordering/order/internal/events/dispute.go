package events

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"slices"
	"strconv"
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
	disputeChangedType  = "platform.engagement.v1.DisputeChanged"
	disputeConsumerName = "order.dispute"
	disputeRefundAction = auditx.ActionReturnDisputeRefund
)

type DisputeReturnStore interface {
	GetReturn(ctx context.Context, id string) (store.OrderReturn, error)
	ConfirmDispute(ctx context.Context, n store.DisputeNews, now time.Time) error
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
	if env.GetType() != disputeChangedType {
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

	var ev engagementv1.DisputeChanged
	if err := proto.Unmarshal(env.GetPayload(), &ev); err != nil {
		return permanent("unmarshal DisputeChanged: %v", err)
	}
	if ev.GetReturnId() == "" || ev.GetDisputeId() == "" || ev.GetVersion() < 1 || ev.GetChangedAt() == nil {
		return permanent("DisputeChanged without return_id, dispute_id, version or changed_at")
	}
	if err := h.route(ctx, &ev); err != nil {
		return err
	}
	if _, err := dedupe.Seen(ctx, h.db, disputeConsumerName, env.GetEventId()); err != nil {
		return err
	}
	return nil
}

func (h *DisputeHandler) route(ctx context.Context, ev *engagementv1.DisputeChanged) error {
	news := store.DisputeNews{
		DisputeID: ev.GetDisputeId(), OrderID: ev.GetOrderId(), ReturnID: ev.GetReturnId(),
		Version: ev.GetVersion(), At: ev.GetChangedAt().AsTime(),
	}
	switch ev.GetStatus() {
	case engagementv1.DisputeStatus_DISPUTE_STATUS_OPEN, engagementv1.DisputeStatus_DISPUTE_STATUS_INVESTIGATING:
		return h.answer(ctx, news, h.returns.ConfirmDispute(ctx, news, time.Now()))
	case engagementv1.DisputeStatus_DISPUTE_STATUS_REJECTED:
		return h.change(ctx, store.Ruling{DisputeNews: news, End: store.HoldDisputeRejected})
	case engagementv1.DisputeStatus_DISPUTE_STATUS_RESOLVED:
		switch ev.GetRuling() {
		case engagementv1.DisputeRuling_DISPUTE_RULING_SELLER_FAVOUR:
			return h.change(ctx, store.Ruling{DisputeNews: news, End: store.HoldRuledForSeller})
		case engagementv1.DisputeRuling_DISPUTE_RULING_BUYER_FAVOUR:
			return h.award(ctx, ev, store.Ruling{
				DisputeNews: news, End: store.HoldRuledForBuyer, Award: ev.GetAwardedValue(), Whole: ev.GetWholeAward(),
			})
		}
		return permanent("DisputeChanged resolved without a ruling")
	}
	return permanent("DisputeChanged with the unknown status %d", ev.GetStatus())
}

func (h *DisputeHandler) award(ctx context.Context, ev *engagementv1.DisputeChanged, ruling store.Ruling) error {
	if ev.GetResolverId() == "" || ruling.Award < 1 {
		return permanent("DisputeChanged for the buyer without resolver_id or awarded_value")
	}
	id := ruling.ReturnID
	ret, err := h.returns.GetReturn(ctx, id)
	if errors.Is(err, store.ErrReturnNotFound) {
		return permanent("return %q not found", id)
	}
	if err != nil {
		return fmt.Errorf("get return %q: %w", id, err)
	}
	if ret.OrderID != ruling.OrderID {
		return permanent("return %q belongs to order %q, not %q", id, ret.OrderID, ruling.OrderID)
	}
	changes, err := h.wouldChange(ctx, ret, ruling)
	if err != nil {
		return err
	}
	if !changes {
		return h.change(ctx, ruling)
	}
	return h.gate.Do(ctx, auditx.Event{
		ActorID:    ev.GetResolverId(),
		Action:     disputeRefundAction,
		TargetType: auditx.TargetReturnRequest,
		TargetID:   id,
		Metadata: map[string]string{
			"order_id":      ret.OrderID,
			"dispute_id":    ruling.DisputeID,
			"ruling":        ev.GetRuling().String(),
			"from_status":   orderv1.ReturnStatus(ret.Status).String(),
			"awarded_value": strconv.FormatInt(ruling.Award, 10),
		},
	}, func(ctx context.Context) error {
		return h.change(ctx, ruling)
	})
}

func (h *DisputeHandler) wouldChange(ctx context.Context, ret store.OrderReturn, ruling store.Ruling) (bool, error) {
	if slices.ContainsFunc(ret.Holds, func(d store.DisputeHold) bool {
		return d.DisputeID == ruling.DisputeID && d.Version == ruling.Version
	}) {
		return false, nil
	}
	open := ret.Status == store.ReturnStatusPending || ret.Status == store.ReturnStatusApproved || ret.Status == store.ReturnStatusRejected
	if u := ret.Undo; u != nil {
		open = u.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES ||
			u.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID
	}
	if !open {
		return false, nil
	}
	cancelled, err := h.returns.OrderCancelledOf(ctx, ret.ID)
	if err != nil {
		return false, fmt.Errorf("read the order of return %q: %w", ret.ID, err)
	}
	return !cancelled, nil
}

func (h *DisputeHandler) change(ctx context.Context, ruling store.Ruling) error {
	_, _, err := h.returns.RuleReturn(ctx, ruling, time.Now())
	return h.answer(ctx, ruling.DisputeNews, err)
}

func (h *DisputeHandler) answer(ctx context.Context, news store.DisputeNews, err error) error {
	switch {
	case err == nil:
		return nil
	case errors.Is(err, store.ErrOrderCancelled):
		h.warnCancelled(ctx, news.ReturnID)
		return nil
	case errors.Is(err, store.ErrReturnNotFound), errors.Is(err, store.ErrNoReturnableRemainder),
		errors.Is(err, store.ErrRulingWaits), errors.Is(err, store.ErrUndoImpossible),
		errors.Is(err, store.ErrDisputeOther), errors.Is(err, store.ErrDisputeIDTaken):
		h.logger.ErrorContext(ctx, "dispute event refused", "return_id", news.ReturnID, "dispute_id", news.DisputeID, "reason", err)
		return permanent("dispute %q of return %q: %v", news.DisputeID, news.ReturnID, err)
	}
	return fmt.Errorf("apply the dispute of return %q: %w", news.ReturnID, err)
}

func (h *DisputeHandler) warnCancelled(ctx context.Context, id string) {
	h.logger.WarnContext(ctx, "ruling on a return of a cancelled order has no effect", "return_id", id)
}
