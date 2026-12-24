package order

import (
	"context"
	"errors"
	"fmt"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func (s *OrderService) CancelBannedSellerOrders(ctx context.Context) (int, error) {
	due, err := s.orderRepo.ListCancellableOfBannedSellers(ctx, lifecycleBatch)
	if err != nil {
		return 0, fmt.Errorf("find orders of banned sellers: %w", err)
	}
	done := 0
	for _, o := range due {
		if ctx.Err() != nil {
			break
		}
		claimed, err := s.claimCancel(ctx, o.ID, orderv1.CancelReason_CANCEL_REASON_SELLER_UNAVAILABLE)
		switch {
		case err == nil:
			done++
			s.returnStockInline(ctx, claimed)
		case errors.Is(err, ErrInvalidStatus), errors.Is(err, store.ErrOrderNotFound):
		default:
			s.logger.ErrorContext(ctx, "cancel order of a banned seller", "order_id", o.ID, "error", err)
		}
	}
	return done, nil
}

func (s *OrderService) returnStockInline(ctx context.Context, claimed store.Order) {
	bg, cancel := context.WithTimeout(context.WithoutCancel(ctx), s.releaseCfg.inlineTimeout)
	defer cancel()
	s.returnStock(bg, claimed)
}
