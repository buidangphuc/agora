package order

import (
	"context"
	"errors"
	"fmt"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// CancelResult is a won cancel: the cancelled order, and whether a stock release
// is still outstanding (parked RELEASE_FAILED for the sweep). The order IS
// Cancelled either way; ReleasePending only says the stock is not back yet.
type CancelResult struct {
	store.Order
	ReleasePending bool
}

// CancelOrder claims Cancelled FIRST with the compare-and-set write (from Pending
// or Paid, design D10). Only the caller that wins the claim then releases the
// order's own reservations by their original ids and the voucher hold placed for
// it, so concurrent cancels restore stock once and a Shipped/Completed/Cancelled
// order releases nothing (ErrInvalidStatus). A failing release is parked
// RELEASE_FAILED and retried by the sweep, which also releases reservations still
// held by a Cancelled order (a crash between claim and release). A voucher release
// failure is logged and never fails the cancel.
func (s *OrderService) CancelOrder(ctx context.Context, id string) (CancelResult, error) {
	return s.CancelOrderWithReason(ctx, id, orderv1.CancelReason_CANCEL_REASON_UNSPECIFIED)
}

// CancelOrderWithReason is CancelOrder storing reason on the claimed row (and so on
// the OrderCancelled fact).
func (s *OrderService) CancelOrderWithReason(ctx context.Context, id string, reason orderv1.CancelReason, opts ...store.StatusOption) (CancelResult, error) {
	return s.cancel(ctx, id, reason, opts...)
}

func (s *OrderService) cancel(ctx context.Context, id string, reason orderv1.CancelReason, opts ...store.StatusOption) (CancelResult, error) {
	claimed, err := s.claimCancel(ctx, id, reason, opts...)
	if err != nil {
		return CancelResult{}, err
	}

	// Everything after the claim runs on a fresh context (AD3): the request may be
	// gone, and neither release may be abandoned because of it. The budget is the
	// short inline one: a release that cannot finish in time is parked and the
	// sweep retries it, so the buyer's cancel still succeeds.
	bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.releaseCfg.inlineTimeout)
	defer cancel()

	var pending bool
	if !store.GoodsAreGone(reason) {
		pending = s.returnStock(bg, claimed)
	}
	_ = s.settleVoucher(bg, claimed)
	if u := claimed.CancelUndo; u != nil && u.XuOwed {
		_ = s.returnXu(bg, *u)
	}
	if claimed.FlashReleaseOwed {
		s.releaseOrderFlashHolds(ctx, claimed)
	}
	return CancelResult{Order: claimed, ReleasePending: pending}, nil
}

func (s *OrderService) claimCancel(ctx context.Context, id string, reason orderv1.CancelReason, opts ...store.StatusOption) (store.Order, error) {
	from := cancelFrom
	switch reason {
	case orderv1.CancelReason_CANCEL_REASON_PAYMENT_EXPIRED:
		from = systemCancelFrom
	case orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE:
		from = enforcementCancelFrom
	case orderv1.CancelReason_CANCEL_REASON_ADMIN_FORCE_FAIL:
		from = staffCancelFrom
	}
	if isParcelReason(reason) {
		from = deliveryCancelFrom
	}
	if store.GoodsAreGone(reason) {
		opts = append(opts, store.WithCancelBearer(orderv1.UndoBearer_UNDO_BEARER_AGORA))
	}
	claimed, err := s.orderRepo.UpdateOrderStatusFrom(ctx, id, store.OrderStatusCancelled, from, "",
		append(opts, store.WithCancelReason(int32(reason)))...)
	if err != nil {
		if errors.Is(err, store.ErrStatusConflict) {
			msg := "order is not in a cancellable status"
			if cur, gerr := s.orderRepo.GetOrder(ctx, id); gerr == nil {
				msg = fmt.Sprintf("cannot cancel order in status %v", cur.Status)
			}
			return store.Order{}, fmt.Errorf("%w: %s", ErrInvalidStatus, msg)
		}
		return store.Order{}, err
	}
	return claimed, nil
}

func (s *OrderService) returnStock(ctx context.Context, claimed store.Order) (pending bool) {
	pending, err := s.releaseOrderReservations(ctx, claimed)
	if err != nil {
		// The order is Cancelled; its reservations still hold stock and the sweep
		// releases them. Never fail a cancel the buyer has been granted.
		s.logger.ErrorContext(ctx, "order cancelled but its release could not be recorded; the sweep will release it",
			"order_id", claimed.ID, "err", err)
		return true
	}
	return pending
}

func (s *OrderService) releasePlatformVoucherIfCheckoutCancelled(ctx context.Context, claimed store.Order) error {
	if claimed.PlatformVoucherCode == "" || claimed.CheckoutID == "" {
		return nil
	}
	siblings, err := s.orderRepo.ListOrdersByCheckout(ctx, claimed.CheckoutID)
	if err != nil {
		return fmt.Errorf("list orders of checkout %s: %w", claimed.CheckoutID, err)
	}
	for _, o := range siblings {
		if o.Status != store.OrderStatusCancelled {
			return nil
		}
	}
	return s.releaseVoucherHold(ctx, platformHoldPrefix+claimed.CheckoutID)
}

// releaseOrderReservations releases every reservation of the order that still
// holds stock (COMMITTED, or parked RELEASE_FAILED) by its original id. pending is
// true when any release was parked for the sweep.
func (s *OrderService) releaseOrderReservations(ctx context.Context, order store.Order) (pending bool, err error) {
	reservations, err := s.sagaRepo.ListReservationsByOrder(ctx, order.ID)
	if err != nil {
		return true, fmt.Errorf("load reservations of order %s: %w", order.ID, err)
	}
	if len(reservations) == 0 && len(order.Items) > 0 {
		s.logger.WarnContext(ctx, "cancelled order has no reservations to release (placed before reservation tracking?)",
			"order_id", order.ID)
	}
	for _, res := range reservations {
		if res.Status != store.ReservationStatusCommitted && res.Status != store.ReservationStatusReleaseFailed {
			continue
		}
		released, perr := s.releaseOrPark(ctx, res)
		if perr != nil {
			return true, perr
		}
		if !released {
			pending = true
		}
	}
	return pending, nil
}
