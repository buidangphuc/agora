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

func (s *OrderService) CreateReturnRequest(ctx context.Context, buyerID, orderID string, ask store.ClaimAsk) (store.OrderReturn, error) {
	if strings.TrimSpace(ask.Note) == "" {
		return store.OrderReturn{}, ErrInvalidReturnReason
	}
	if orderID == "" {
		return store.OrderReturn{}, store.ErrOrderNotFound
	}
	if err := ask.CheckRequest(); err != nil {
		return store.OrderReturn{}, err
	}

	order, err := s.orderRepo.GetOrder(ctx, orderID)
	if err != nil {
		return store.OrderReturn{}, err
	}

	if order.BuyerID != buyerID {
		return store.OrderReturn{}, ErrUnauthorizedReturn
	}

	req := store.OrderReturn{
		OrderID:      orderID,
		BuyerID:      buyerID,
		SellerID:     order.SellerID,
		Reason:       ask.Note,
		ReasonCode:   ask.Reason,
		Kind:         ask.Kind,
		Lines:        ask.Lines,
		RefundAmount: ask.Amount,
		RequestKey:   ask.Key,
		Status:       store.ReturnStatusPending,
	}

	created, err := s.returnRepo.CreateReturnCapped(ctx, req, s.now())
	if err != nil {
		for _, known := range []error{
			store.ErrReturnExceedsRemainder, store.ErrNoReturnableRemainder, store.ErrOrderNotReturnable,
			store.ErrReturnWindowClosed, store.ErrOrderNotFound, store.ErrOrderNotDelivered,
			store.ErrInvalidClaim, store.ErrClaimedWithoutGoods, store.ErrReturnUnitsTaken, store.ErrRequestKeyTaken,
		} {
			if errors.Is(err, known) {
				return store.OrderReturn{}, claimError(err)
			}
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

func (s *OrderService) GetReturnRequest(ctx context.Context, id string) (store.OrderReturn, error) {
	return s.returnRepo.GetReturn(ctx, id)
}

func (s *OrderService) DecideReturn(ctx context.Context, id string, decision orderv1.ReturnDecision, by store.By, opts ...store.TransitionOption) (store.OrderReturn, error) {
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
		updated, err = s.returnRepo.RefundReturn(ctx, id, by)
	} else {
		updated, err = s.returnRepo.TransitionReturn(ctx, id, existing.Status, target, by, opts...)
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

// CanEscalate reports whether the buyer can dispute a return.
func CanEscalate(ret store.OrderReturn, o store.Order, now time.Time) bool {
	return store.CanEscalate(ret, o, now)
}

// CanEscalate evaluates CanEscalate against the service clock.
func (s *OrderService) CanEscalate(ret store.OrderReturn, o store.Order) bool {
	return CanEscalate(ret, o, s.now())
}
