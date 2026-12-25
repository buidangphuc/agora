package order

import (
	"context"
	"fmt"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func PartsOfReturn(ret store.OrderReturn, o store.Order, all []store.OrderReturn) store.ReturnParts {
	if ret.ValuedAt != nil {
		return store.ReturnParts{Cash: ret.CashPart, Xu: ret.XuPart, Voucher: ret.VoucherPart}
	}
	if o.PaidAt != nil {
		return store.ReturnParts{}
	}
	var before int64
	for _, other := range all {
		if other.ValuedAt != nil {
			before += other.RefundAmount
		}
	}
	return o.PartsOf(before, ret.RefundAmount)
}

func (s *OrderService) ValueCodReturns(ctx context.Context, now time.Time) (int, error) {
	due, err := s.returnRepo.ListValuable(ctx, now.Add(-approvedCashGrace), lifecycleBatch)
	if err != nil {
		return 0, err
	}
	done := 0
	for _, ret := range due {
		valued, err := s.returnRepo.ValueReturn(ctx, ret.ID)
		if err != nil {
			s.logger.ErrorContext(ctx, "value return", "return_id", ret.ID, "error", err)
			continue
		}
		if valued.ValuedAt != nil {
			done++
		}
		s.returnXuInline(ctx, valued)
	}
	return done, nil
}

func (s *OrderService) returnXuInline(ctx context.Context, ret store.OrderReturn) {
	if ret.XuReturnOwed {
		_ = s.returnXu(ctx, ret)
	}
}

func (s *OrderService) returnXu(ctx context.Context, ret store.OrderReturn) error {
	ctx, cancel := context.WithTimeout(ctx, s.releaseCfg.timeout)
	defer cancel()
	if _, err := s.xu.ReturnXu(ctx, &promotionv1.ReturnXuRequest{OrderId: ret.OrderID, RefundKey: "return:" + ret.ID, AmountXu: ret.XuPart}); err != nil {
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
