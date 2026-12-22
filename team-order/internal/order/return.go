package order

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/buidangphuc/team-order/internal/store"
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

	// The cap (order total minus the order's non-rejected returns) is checked and
	// the return inserted under one per-order lock, so concurrent requests never
	// exceed the order total.
	created, err := s.returnRepo.CreateReturnCapped(ctx, req, order.TotalAmount)
	if err != nil {
		switch {
		case errors.Is(err, store.ErrReturnExceedsRemainder):
			return store.OrderReturn{}, fmt.Errorf("%w: %w", ErrInvalidRefundAmount, err)
		case errors.Is(err, store.ErrNoReturnableRemainder):
			return store.OrderReturn{}, ErrNothingToReturn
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

	// Validate status transitions
	switch existing.Status {
	case store.ReturnStatusPending:
		if newStatus != store.ReturnStatusApproved && newStatus != store.ReturnStatusRejected {
			return store.OrderReturn{}, fmt.Errorf("%w: pending can only transition to approved or rejected", ErrInvalidReturnStatus)
		}
	case store.ReturnStatusApproved:
		if newStatus != store.ReturnStatusRefunded && newStatus != store.ReturnStatusRejected {
			return store.OrderReturn{}, fmt.Errorf("%w: approved can only transition to refunded or rejected", ErrInvalidReturnStatus)
		}
	case store.ReturnStatusRejected, store.ReturnStatusRefunded:
		return store.OrderReturn{}, fmt.Errorf("%w: return is already in terminal state %v", ErrInvalidReturnStatus, existing.Status)
	default:
		return store.OrderReturn{}, fmt.Errorf("%w: unknown return status %v", ErrInvalidReturnStatus, existing.Status)
	}

	// Only an order paid through team-payment can have its return refunded in the
	// system (design D5). paid_at is written only by the Pending -> Paid CAS and
	// never cleared, so checking it outside the transition cannot be raced.
	if newStatus == store.ReturnStatusRefunded {
		order, err := s.orderRepo.GetOrder(ctx, existing.OrderID)
		if err != nil {
			return store.OrderReturn{}, fmt.Errorf("get order %s of return %s: %w", existing.OrderID, id, err)
		}
		if order.PaidAt == nil {
			return store.OrderReturn{}, ErrNotPaidOnline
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

	return updated, nil
}

// CanEscalate reports whether a return can be escalated: it was rejected and its
// order is either shipped, or completed with the return window still open.
func CanEscalate(ret store.OrderReturn, o store.Order, now time.Time) bool {
	if ret.Status != store.ReturnStatusRejected {
		return false
	}
	switch o.Status {
	case store.OrderStatusShipped:
		return true
	case store.OrderStatusCompleted:
		return o.ReturnWindowEndsAt != nil && now.Before(*o.ReturnWindowEndsAt)
	}
	return false
}

// CanEscalate evaluates CanEscalate against the service clock.
func (s *OrderService) CanEscalate(ret store.OrderReturn, o store.Order) bool {
	return CanEscalate(ret, o, s.now())
}
