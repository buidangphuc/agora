package order

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

// PartsOfReturn gives the cash, the xu and the voucher of a return of an order that was never paid online: the decided
// parts, else a preview.
func PartsOfReturn(ret store.OrderReturn, o store.Order, all []store.OrderReturn) store.ReturnParts {
	if u := ret.Undo; u != nil {
		if u.Channel != orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH {
			return store.ReturnParts{}
		}
		return store.ReturnParts{Cash: u.Money, Xu: u.Xu, Voucher: u.Voucher}
	}
	if o.PaidAt != nil {
		return store.ReturnParts{}
	}
	var reservedGoods, reservedShipping int64
	for _, other := range all {
		if other.ID != ret.ID && (other.Status == store.ReturnStatusPending || other.Status == store.ReturnStatusApproved) {
			reservedGoods, reservedShipping = reservedGoods+other.GoodsAmount, reservedShipping+other.ShippingAmount
		}
	}
	d, err := store.PlanUndo(o, store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Return: &ret}, reservedGoods, reservedShipping)
	if err != nil {
		return store.ReturnParts{}
	}
	return store.ReturnParts{Cash: d.Undo.Money, Xu: d.Undo.Xu, Voucher: d.Undo.Voucher}
}

// ReportCashPaid records that the seller says he paid the cash of a return, and decides its refund first when it is only approved.
func (s *OrderService) ReportCashPaid(ctx context.Context, id string) (store.OrderReturn, error) {
	ret, err := s.returnRepo.GetReturn(ctx, id)
	if err != nil {
		return store.OrderReturn{}, err
	}
	if ret.Status == store.ReturnStatusApproved {
		o, err := s.orderRepo.GetOrder(ctx, ret.OrderID)
		if err != nil {
			return store.OrderReturn{}, fmt.Errorf("get order %s of return %s: %w", ret.OrderID, id, err)
		}
		if o.PaidAt != nil {
			return store.OrderReturn{}, fmt.Errorf("%w: an order paid online is refunded in the system", ErrInvalidReturnStatus)
		}
		if _, err := s.returnRepo.RefundReturn(ctx, id, orderv1.UndoActor_UNDO_ACTOR_SELLER); err != nil && !errors.Is(err, store.ErrReturnStatusConflict) {
			return store.OrderReturn{}, err
		}
	}
	reported, err := s.returnRepo.ReportCashPaid(ctx, id)
	if errors.Is(err, store.ErrReturnStatusConflict) {
		return store.OrderReturn{}, fmt.Errorf("%w: no cash is owed on this return", ErrInvalidReturnStatus)
	}
	if err != nil {
		return store.OrderReturn{}, err
	}
	s.returnXuInline(ctx, reported)
	return reported, nil
}

// ConfirmCashReceived records that the buyer has the cash of a return.
func (s *OrderService) ConfirmCashReceived(ctx context.Context, id string) (store.OrderReturn, error) {
	return openCash(s.returnRepo.ConfirmCash(ctx, id))
}

// CloseCashClaim ends a cash that the seller still owes without a payment.
func (s *OrderService) CloseCashClaim(ctx context.Context, id, note string) (store.OrderReturn, error) {
	return openCash(s.returnRepo.CloseCash(ctx, id, note))
}

func openCash(ret store.OrderReturn, err error) (store.OrderReturn, error) {
	if errors.Is(err, store.ErrReturnStatusConflict) {
		return store.OrderReturn{}, fmt.Errorf("%w: no cash is open on this return", ErrInvalidReturnStatus)
	}
	return ret, err
}

func (s *OrderService) FinishReportedCash(ctx context.Context, now time.Time) (int, error) {
	due, err := s.returnRepo.ListReportedCash(ctx, now.Add(-cashAnswerWindow), lifecycleBatch)
	if err != nil {
		return 0, err
	}
	done := 0
	for _, id := range due {
		_, err := s.returnRepo.FinishReportedCash(ctx, id)
		switch {
		case err == nil:
			done++
		case errors.Is(err, store.ErrReturnStatusConflict), errors.Is(err, store.ErrReturnNotFound):
		default:
			s.logger.ErrorContext(ctx, "finish reported cash", "return_id", id, "error", err)
		}
	}
	return done, nil
}

func (s *OrderService) returnXuInline(ctx context.Context, ret store.OrderReturn) {
	if ret.Undo != nil && ret.Undo.XuOwed {
		_ = s.returnXu(ctx, ret)
	}
}

func (s *OrderService) returnXu(ctx context.Context, ret store.OrderReturn) error {
	ctx, cancel := context.WithTimeout(ctx, s.releaseCfg.timeout)
	defer cancel()
	if _, err := s.xu.ReturnXu(ctx, &promotionv1.ReturnXuRequest{OrderId: ret.OrderID, RefundKey: "return:" + ret.ID, AmountXu: ret.Undo.Xu}); err != nil {
		s.logger.WarnContext(ctx, "the xu of a return were not given back; the sweep retries it", "return_id", ret.ID, "err", err)
		return err
	}
	if err := s.returnRepo.ClearXuReturnOwed(ctx, ret.ID); err != nil {
		s.logger.ErrorContext(ctx, "failed to clear the owed xu of a return", "return_id", ret.ID, "err", err)
	}
	return nil
}

func (s *OrderService) sweepOwedReturnXu(ctx context.Context) error {
	page, err := s.returnRepo.ListXuReturnOwed(ctx, s.owedReturnXu, lifecycleBatch)
	if err == nil && len(page) == 0 && s.owedReturnXu != "" {
		s.owedReturnXu = ""
		page, err = s.returnRepo.ListXuReturnOwed(ctx, "", lifecycleBatch)
	}
	if err != nil {
		return fmt.Errorf("find returns owing xu: %w", err)
	}
	for _, ret := range page {
		if ctx.Err() != nil {
			return nil
		}
		err := s.returnXu(ctx, ret)
		s.owedReturnXu = ret.ID
		if isPromotionDown(err) {
			return nil
		}
	}
	if len(page) < lifecycleBatch {
		s.owedReturnXu = ""
	}
	return nil
}
