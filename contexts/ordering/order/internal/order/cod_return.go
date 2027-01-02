package order

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// ReportCashPaid records that the seller says he paid the cash of a decided return.
func (s *OrderService) ReportCashPaid(ctx context.Context, id string, by store.By) (store.OrderReturn, error) {
	return openCash(s.returnRepo.ReportCashPaid(ctx, id, by))
}

// ConfirmCashReceived records that the buyer has the cash of a return.
func (s *OrderService) ConfirmCashReceived(ctx context.Context, id string, by store.By) (store.OrderReturn, error) {
	return openCash(s.returnRepo.ConfirmCash(ctx, id, by))
}

// CloseCashClaim ends a cash that the seller still owes without a payment.
func (s *OrderService) CloseCashClaim(ctx context.Context, id string, reason orderv1.CaseCloseReason, note string, by store.By) (store.OrderReturn, error) {
	return openCash(s.returnRepo.CloseCash(ctx, id, reason, note, by))
}

func openCash(ret store.OrderReturn, err error) (store.OrderReturn, error) {
	if errors.Is(err, store.ErrReturnStatusConflict) {
		return store.OrderReturn{}, fmt.Errorf("%w: no cash is open on this return", ErrInvalidReturnStatus)
	}
	return ret, err
}

func (s *OrderService) FinishReportedCash(ctx context.Context, now time.Time) (int, error) {
	due, err := s.returnRepo.ListReportedCash(ctx, now, lifecycleBatch)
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
