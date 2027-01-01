package order

import (
	"context"
	"errors"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// lifecycleBatch bounds how many orders one pass handles per tick.
const lifecycleBatch = 100

// DefaultPaymentReminderBefore is how long before the deadline the reminder goes out.
const DefaultPaymentReminderBefore = 2 * time.Hour

// WithPaymentReminderBefore sets how long before an order's payment deadline its
// reminder is emitted.
func WithPaymentReminderBefore(d time.Duration) OrderServiceOption {
	return func(s *OrderService) { s.paymentReminderBefore = d }
}

// SweepLifecycle runs one lifecycle tick at now. Each pass
// handles at most lifecycleBatch orders and is safe to repeat and to run on
// several replicas (the stamp is a compare-and-set).
func (s *OrderService) SweepLifecycle(ctx context.Context, now time.Time) {
	// Passes are independent: a failure in one is logged and never stops the next.
	// Expiry runs first so an order already past its deadline is never reminded.
	s.expireUnpaid(ctx, now)
	s.remindUnpaid(ctx, now)
	s.remindLateShipments(ctx, now)
	if _, err := s.AutoCompleteShipped(ctx, now); err != nil {
		s.logger.ErrorContext(ctx, "auto-complete shipped orders", "error", err)
	}
	if _, err := s.AutoApproveReturns(ctx, now); err != nil {
		s.logger.ErrorContext(ctx, "auto-approve returns", "error", err)
	}
	if _, err := s.AutoRefundReturns(ctx, now); err != nil {
		s.logger.ErrorContext(ctx, "auto-refund returns", "error", err)
	}
	if _, err := s.FinishReportedCash(ctx, now); err != nil {
		s.logger.ErrorContext(ctx, "finish reported cash", "error", err)
	}
	if _, err := s.CloseReturnWindows(ctx, now); err != nil {
		s.logger.ErrorContext(ctx, "close the returns of completed orders", "error", err)
	}
	if _, err := s.CancelBannedSellerOrders(ctx); err != nil {
		s.logger.ErrorContext(ctx, "cancel orders of banned sellers", "error", err)
	}
	s.settleVouchers(ctx)
	if _, err := s.AskUndosAgain(ctx, now); err != nil {
		s.logger.ErrorContext(ctx, "ask payment about undos again", "error", err)
	}
}

// AutoCompleteShipped completes up to one batch of SHIPPED orders whose
// auto-complete deadline has passed and that no return blocks, as the system. It
// returns how many it completed; an order that lost a race (confirmed, completed
// or moved meanwhile) is skipped.
func (s *OrderService) AutoCompleteShipped(ctx context.Context, now time.Time) (int, error) {
	due, err := s.orderRepo.ListAutoCompletable(ctx, now, lifecycleBatch)
	if err != nil {
		return 0, err
	}
	done := 0
	for _, o := range due {
		completed, err := s.orderRepo.UpdateOrderStatusFrom(ctx, o.ID, store.OrderStatusCompleted,
			AllowedFrom(store.OrderStatusCompleted, ActorSystem), "",
			store.WithCompletedBy(int32(orderv1.CompletedBy_COMPLETED_BY_SYSTEM)))
		switch {
		case err == nil:
			done++
			s.settleVoucherInline(ctx, completed)
		case errors.Is(err, store.ErrStatusConflict), errors.Is(err, store.ErrOrderNotFound):
		default:
			s.logger.ErrorContext(ctx, "auto-complete order", "order_id", o.ID, "error", err)
		}
	}
	return done, nil
}

// AutoApproveReturns approves up to one batch of PENDING returns whose answer
// window has passed. It returns how many it approved; a return the seller answered
// first is skipped.
func (s *OrderService) AutoApproveReturns(ctx context.Context, now time.Time) (int, error) {
	due, err := s.returnRepo.ListAutoApprovable(ctx, now, lifecycleBatch)
	if err != nil {
		return 0, err
	}
	return s.moveDueReturns(ctx, due, store.ReturnStatusPending, store.ReturnStatusApproved, "auto-approve return"), nil
}

func (s *OrderService) AutoRefundReturns(ctx context.Context, now time.Time) (int, error) {
	due, err := s.returnRepo.ListAutoRefundable(ctx, now, lifecycleBatch)
	if err != nil {
		return 0, err
	}
	done := 0
	for _, ret := range due {
		decided, err := s.returnRepo.RefundReturn(ctx, ret.ID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SYSTEM})
		switch {
		case err == nil:
			done++
			s.returnXuInline(ctx, decided.Undo)
		case errors.Is(err, store.ErrReturnStatusConflict), errors.Is(err, store.ErrReturnNotFound), errors.Is(err, store.ErrOrderCancelled):
		default:
			s.logger.ErrorContext(ctx, "auto-refund return", "return_id", ret.ID, "error", err)
		}
	}
	return done, nil
}

func (s *OrderService) CloseReturnWindows(ctx context.Context, now time.Time) (int, error) {
	due, err := s.returnRepo.ListClosableOrders(ctx, now, lifecycleBatch)
	if err != nil {
		return 0, err
	}
	cancelled, err := s.returnRepo.ListClosableCancelledOrders(ctx, lifecycleBatch)
	if err != nil {
		return 0, err
	}
	due = append(due, cancelled...)
	done := 0
	for _, id := range due {
		closed, err := s.returnRepo.CloseReturns(ctx, id, now)
		if err != nil {
			s.logger.ErrorContext(ctx, "close the returns of an order", "order_id", id, "error", err)
			continue
		}
		if closed {
			done++
		}
	}
	return done, nil
}

func (s *OrderService) moveDueReturns(ctx context.Context, due []store.OrderReturn, from, to store.ReturnStatus, what string) int {
	done := 0
	for _, ret := range due {
		_, err := s.returnRepo.TransitionReturn(ctx, ret.ID, from, to, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SYSTEM})
		switch {
		case err == nil:
			done++
		case errors.Is(err, store.ErrReturnStatusConflict), errors.Is(err, store.ErrReturnNotFound), errors.Is(err, store.ErrOrderCancelled):
		default:
			s.logger.ErrorContext(ctx, what, "return_id", ret.ID, "error", err)
		}
	}
	return done
}

func (s *OrderService) expireUnpaid(ctx context.Context, now time.Time) {
	due, err := s.orderRepo.FindExpired(ctx, now, lifecycleBatch)
	if err != nil {
		s.logger.ErrorContext(ctx, "find expired orders", "error", err)
		return
	}
	for _, o := range due {
		if _, err := s.CancelOrderWithReason(ctx, o.ID, orderv1.CancelReason_CANCEL_REASON_PAYMENT_EXPIRED); err != nil {
			// Lost the race (paid, cancelled or expired by another replica): nothing to do.
			if !errors.Is(err, ErrInvalidStatus) && !errors.Is(err, store.ErrOrderNotFound) {
				s.logger.ErrorContext(ctx, "expire unpaid order", "order_id", o.ID, "error", err)
			}
		}
	}
}

func (s *OrderService) remindUnpaid(ctx context.Context, now time.Time) {
	before := s.paymentReminderBefore
	if before <= 0 {
		before = DefaultPaymentReminderBefore
	}
	due, err := s.orderRepo.FindReminderDue(ctx, now, before, lifecycleBatch)
	if err != nil {
		s.logger.ErrorContext(ctx, "find orders due a payment reminder", "error", err)
		return
	}
	for _, o := range due {
		if _, err := s.orderRepo.MarkReminderSent(ctx, o.ID, now); err != nil {
			// Lost the race (another replica, paid or cancelled meanwhile): nothing to send.
			if !errors.Is(err, store.ErrStatusConflict) && !errors.Is(err, store.ErrOrderNotFound) {
				s.logger.ErrorContext(ctx, "mark payment reminder sent", "order_id", o.ID, "error", err)
			}
		}
	}
}

func (s *OrderService) remindLateShipments(ctx context.Context, now time.Time) {
	due, err := s.orderRepo.FindLateShipments(ctx, now, lifecycleBatch)
	if err != nil {
		s.logger.ErrorContext(ctx, "find late shipments", "error", err)
		return
	}
	for _, o := range due {
		if _, err := s.orderRepo.MarkShipReminderSent(ctx, o.ID, now); err != nil &&
			!errors.Is(err, store.ErrStatusConflict) && !errors.Is(err, store.ErrOrderNotFound) {
			s.logger.ErrorContext(ctx, "mark ship reminder sent", "order_id", o.ID, "error", err)
		}
	}
}
