package order

import (
	"context"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

// AskUndosAgain asks payment once more about up to one batch of undos that are due.
func (s *OrderService) AskUndosAgain(ctx context.Context, now time.Time) (int, error) {
	return s.orderRepo.AskUndosAgain(ctx, now, lifecycleBatch)
}

func (s *OrderService) GetUndoState(ctx context.Context, undoID string) (store.UndoState, error) {
	return s.orderRepo.GetUndoState(ctx, undoID)
}

func (s *OrderService) RetryUndo(ctx context.Context, undoID string) (paymentv1.UndoBookingState, error) {
	return s.orderRepo.RetryUndo(ctx, undoID, s.now())
}
