package order

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

// ── RMA / Return Management ──

func (s *OrderService) CreateReturnRequest(ctx context.Context, buyerID, orderID, reason string, refundAmount int64) (store.OrderReturn, error) {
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

	if order.Status != store.OrderStatusShipped && order.Status != store.OrderStatusCompleted {
		return store.OrderReturn{}, fmt.Errorf("%w: status %v", ErrOrderCannotBeReturned, order.Status)
	}
	if order.Status == store.OrderStatusCompleted && order.ReturnWindowEndsAt != nil &&
		!s.now().Before(*order.ReturnWindowEndsAt) {
		return store.OrderReturn{}, ErrReturnWindowClosed
	}

	req := store.OrderReturn{
		OrderID:      orderID,
		BuyerID:      buyerID,
		SellerID:     order.SellerID,
		Reason:       reason,
		RefundAmount: refundAmount, // <= 0 means "the remainder"
		Status:       store.ReturnStatusPending,
	}

	// The cap (order value minus the order's non-rejected returns) is checked and
	// the return inserted under one per-order lock, so concurrent requests never
	// exceed the order value.
	created, err := s.returnRepo.CreateReturnCapped(ctx, req, order.Value(), s.now())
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
		case errors.Is(err, store.ErrOrderNotFound):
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

func (s *OrderService) UpdateReturnStatus(ctx context.Context, id string, newStatus store.ReturnStatus) (store.OrderReturn, error) {
	existing, err := s.returnRepo.GetReturn(ctx, id)
	if err != nil {
		return store.OrderReturn{}, err
	}

	if err := CheckReturnTransition(existing.Status, newStatus, ActorSeller); err != nil {
		return store.OrderReturn{}, err
	}

	if newStatus == store.ReturnStatusRejected && existing.ValuedAt != nil {
		return store.OrderReturn{}, fmt.Errorf("%w: the xu and the voucher share of the return are already given back", ErrInvalidReturnStatus)
	}

	// Only an order paid through the payment service can have its return refunded in the
	// system (design D5). paid_at is written only by the Pending -> Paid CAS and
	// never cleared, so checking it outside the transition cannot be raced.
	if newStatus == store.ReturnStatusRefunded || newStatus == store.ReturnStatusSettledOutside {
		order, err := s.orderRepo.GetOrder(ctx, existing.OrderID)
		if err != nil {
			return store.OrderReturn{}, fmt.Errorf("get order %s of return %s: %w", existing.OrderID, id, err)
		}
		if newStatus == store.ReturnStatusRefunded && order.PaidAt == nil {
			return store.OrderReturn{}, ErrNotPaidOnline
		}
		if newStatus == store.ReturnStatusSettledOutside && order.PaidAt != nil {
			return store.OrderReturn{}, fmt.Errorf("%w: an order paid online is refunded in the system", ErrInvalidReturnStatus)
		}
	}

	// A compare-and-set from the status read above: a concurrent transition that
	// got there first makes this one lose (ErrInvalidReturnStatus).
	updated, err := s.returnRepo.TransitionReturn(ctx, id, existing.Status, newStatus)
	if err != nil {
		if errors.Is(err, store.ErrReturnStatusConflict) {
			return store.OrderReturn{}, fmt.Errorf("%w: return status changed concurrently", ErrInvalidReturnStatus)
		}
		return store.OrderReturn{}, err
	}

	s.logger.InfoContext(ctx, "updated return request status",
		"return_id", id,
		"old_status", int(existing.Status),
		"new_status", int(newStatus),
	)

	s.returnXuInline(ctx, updated)
	return updated, nil
}

const approvedCashGrace = 3 * 24 * time.Hour

// CanEscalate reports whether the buyer can dispute a return: a rejection while the order is
// shipped, inside the return window or fresh; a fresh settlement outside the system; and an
// approved return of an order never paid online that the seller left open.
func CanEscalate(ret store.OrderReturn, o store.Order, now time.Time) bool {
	fresh := now.Before(ret.StatusChangedAt.Add(store.ReturnClaimWindow))
	switch ret.Status {
	case store.ReturnStatusSettledOutside:
		return fresh
	case store.ReturnStatusApproved:
		return o.PaidAt == nil && !now.Before(ret.StatusChangedAt.Add(approvedCashGrace))
	case store.ReturnStatusRejected:
		switch o.Status {
		case store.OrderStatusShipped:
			return true
		case store.OrderStatusCompleted:
			return fresh || (o.ReturnWindowEndsAt != nil && now.Before(*o.ReturnWindowEndsAt))
		}
	}
	return false
}

// CanEscalate evaluates CanEscalate against the service clock.
func (s *OrderService) CanEscalate(ret store.OrderReturn, o store.Order) bool {
	return CanEscalate(ret, o, s.now())
}
