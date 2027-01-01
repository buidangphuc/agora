package order

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// ── RMA / Return Management ──

func (s *OrderService) CreateReturnRequest(
	ctx context.Context, buyerID, orderID, reason string, refundAmount int64, reasonCode orderv1.ReturnReason,
) (store.OrderReturn, error) {
	if strings.TrimSpace(reason) == "" {
		return store.OrderReturn{}, ErrInvalidReturnReason
	}
	if orderID == "" {
		return store.OrderReturn{}, store.ErrOrderNotFound
	}

	order, err := s.orderRepo.GetOrder(ctx, orderID)
	if err != nil {
		return store.OrderReturn{}, err
	}

	if order.BuyerID != buyerID {
		return store.OrderReturn{}, ErrUnauthorizedReturn
	}

	switch err := store.CheckReturnable(order, s.now()); {
	case errors.Is(err, store.ErrOrderNotReturnable):
		return store.OrderReturn{}, fmt.Errorf("%w: status %v", ErrOrderCannotBeReturned, order.Status)
	case errors.Is(err, store.ErrReturnWindowClosed):
		return store.OrderReturn{}, ErrReturnWindowClosed
	case err != nil:
		return store.OrderReturn{}, err
	}

	req := store.OrderReturn{
		OrderID:      orderID,
		BuyerID:      buyerID,
		SellerID:     order.SellerID,
		Reason:       reason,
		ReasonCode:   reasonCode,
		RefundAmount: refundAmount, // <= 0 means "the remainder"
		Status:       store.ReturnStatusPending,
	}

	// The cap (what was paid less what is undone or claimed) is checked and
	// the return inserted under one per-order lock, so concurrent requests never
	// exceed the order value.
	created, err := s.returnRepo.CreateReturnCapped(ctx, req, s.now())
	if err != nil {
		switch {
		case errors.Is(err, store.ErrReturnExceedsRemainder):
			return store.OrderReturn{}, fmt.Errorf("%w: %w", ErrInvalidRefundAmount, err)
		case errors.Is(err, store.ErrNoReturnableRemainder):
			return store.OrderReturn{}, ErrNothingToReturn
		case errors.Is(err, store.ErrOrderNotReturnable):
			return store.OrderReturn{}, ErrOrderCannotBeReturned
		case errors.Is(err, store.ErrReturnWindowClosed):
			return store.OrderReturn{}, ErrReturnWindowClosed
		case errors.Is(err, store.ErrOrderNotFound), errors.Is(err, store.ErrOrderNotDelivered):
			return store.OrderReturn{}, err
		}
		return store.OrderReturn{}, fmt.Errorf("create return in repo: %w", err)
	}
	s.logger.InfoContext(ctx, "created return request",
		"return_id", created.ID,
		"order_id", orderID,
		"refund_amount", created.RefundAmount,
	)

	return created, nil
}

// ListOrderReturns lists an order's returns, newest first. Authorisation (the
// order's buyer, seller or an admin) is the caller's job.
func (s *OrderService) ListOrderReturns(ctx context.Context, orderID string) ([]store.OrderReturn, error) {
	return s.returnRepo.ListReturnsByOrder(ctx, orderID)
}

func (s *OrderService) GetReturnRequest(ctx context.Context, id string) (store.OrderReturn, error) {
	return s.returnRepo.GetReturn(ctx, id)
}

func (s *OrderService) DecideReturn(ctx context.Context, id string, decision orderv1.ReturnDecision, actor orderv1.UndoActor) (store.OrderReturn, error) {
	existing, err := s.returnRepo.GetReturn(ctx, id)
	if err != nil {
		return store.OrderReturn{}, err
	}

	var target store.ReturnStatus
	switch decision {
	case orderv1.ReturnDecision_RETURN_DECISION_APPROVE:
		target = store.ReturnStatusApproved
	case orderv1.ReturnDecision_RETURN_DECISION_REJECT:
		target = store.ReturnStatusRejected
	case orderv1.ReturnDecision_RETURN_DECISION_REFUND_NOW:
		target = store.ReturnStatusRefundDecided
	}
	if err := CheckReturnTransition(existing.Status, target, ActorSeller); err != nil {
		return store.OrderReturn{}, err
	}

	// A compare-and-set from the status read above: a concurrent transition that
	// got there first makes this one lose (ErrInvalidReturnStatus).
	var updated store.OrderReturn
	if target == store.ReturnStatusRefundDecided {
		updated, err = s.returnRepo.RefundReturn(ctx, id, actor)
	} else {
		updated, err = s.returnRepo.TransitionReturn(ctx, id, existing.Status, target, actor)
	}
	if err != nil {
		if errors.Is(err, store.ErrReturnStatusConflict) {
			return store.OrderReturn{}, fmt.Errorf("%w: return status changed concurrently", ErrInvalidReturnStatus)
		}
		return store.OrderReturn{}, err
	}

	s.logger.InfoContext(ctx, "decided return request",
		"return_id", id,
		"old_status", int(existing.Status),
		"new_status", int(target),
	)

	s.returnXuInline(ctx, updated.Undo)
	return updated, nil
}

// cashAnswerWindow is how long the buyer has to dispute a report that the cash was paid.
const cashAnswerWindow = 7 * 24 * time.Hour

// CanEscalate reports whether the buyer can dispute a return: a rejection while the order is
// shipped, inside the return window or fresh; cash that the seller still owes after his grace
// time; and a fresh report that the cash was paid.
func CanEscalate(ret store.OrderReturn, o store.Order, now time.Time) bool {
	if u := ret.Undo; u != nil {
		switch u.MoneyState {
		case orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES:
			return u.DisputeFrom != nil && !now.Before(*u.DisputeFrom)
		case orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID:
			return now.Before(u.MoneyStateAt.Add(cashAnswerWindow))
		}
		return false
	}
	if ret.Status == store.ReturnStatusRejected {
		switch o.Status {
		case store.OrderStatusShipped:
			return true
		case store.OrderStatusCompleted:
			return now.Before(ret.StatusChangedAt.Add(store.ReturnClaimWindow)) || (o.ReturnWindowEndsAt != nil && now.Before(*o.ReturnWindowEndsAt))
		}
	}
	return false
}

// CanEscalate evaluates CanEscalate against the service clock.
func (s *OrderService) CanEscalate(ret store.OrderReturn, o store.Order) bool {
	return CanEscalate(ret, o, s.now())
}
