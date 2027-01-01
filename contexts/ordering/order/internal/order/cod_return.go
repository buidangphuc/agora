package order

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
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
	var before store.Before
	for _, other := range all {
		if other.Undo != nil && other.Undo.AllGoodsUndone {
			before.GoodsClosed = true
		}
		if other.ID != ret.ID && (other.Status == store.ReturnStatusPending || other.Status == store.ReturnStatusApproved) {
			before.ReservedGoods, before.ReservedShipping = before.ReservedGoods+other.GoodsAmount, before.ReservedShipping+other.ShippingAmount
		}
	}
	d, err := store.PlanUndo(o, store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Return: &ret}, before)
	if err != nil {
		return store.ReturnParts{}
	}
	return store.ReturnParts{Cash: d.Undo.Money, Xu: d.Undo.Xu, Voucher: d.Undo.Voucher}
}

// ReportCashPaid records that the seller says he paid the cash of a decided return.
func (s *OrderService) ReportCashPaid(ctx context.Context, id string, by store.By) (store.OrderReturn, error) {
	return openCash(s.returnRepo.ReportCashPaid(ctx, id, by))
}

// ConfirmCashReceived records that the buyer has the cash of a return.
func (s *OrderService) ConfirmCashReceived(ctx context.Context, id string, by store.By) (store.OrderReturn, error) {
	return openCash(s.returnRepo.ConfirmCash(ctx, id, by))
}

// CloseCashClaim ends a cash that the seller still owes without a payment.
func (s *OrderService) CloseCashClaim(ctx context.Context, id, note string, by store.By) (store.OrderReturn, error) {
	return openCash(s.returnRepo.CloseCash(ctx, id, note, by))
}

func openCash(ret store.OrderReturn, err error) (store.OrderReturn, error) {
	if errors.Is(err, store.ErrReturnStatusConflict) {
		return store.OrderReturn{}, fmt.Errorf("%w: no cash is open on this return", ErrInvalidReturnStatus)
	}
	return ret, err
}

func (s *OrderService) FinishReportedCash(ctx context.Context, now time.Time) (int, error) {
	due, err := s.returnRepo.ListReportedCash(ctx, now.Add(-store.CashAnswerWindow), lifecycleBatch)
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
