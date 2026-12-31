package payment

import (
	"context"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

// BookUndo books or refuses an undo and answers it. A refusal is not an error.
func (s *Service) BookUndo(ctx context.Context, in store.UndoAsked) error {
	if s.settle == nil {
		return ErrSettlementNotConfigured
	}
	answer, err := s.settle.BookUndo(ctx, in)
	if err != nil {
		return err
	}
	if answer.State == paymentv1.UndoBookingState_UNDO_BOOKING_STATE_REFUSED {
		s.logger.ErrorContext(ctx, "undo refused", "undo_id", answer.UndoID, "code", answer.Code.String())
	}
	return nil
}

func (s *Service) MoveUndoCash(ctx context.Context, undoID string, state orderv1.UndoMoneyState) error {
	if s.settle == nil {
		return ErrSettlementNotConfigured
	}
	return s.settle.MoveUndoCash(ctx, undoID, state)
}
