package order

import (
	"context"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func (s *OrderService) OpenDisputeHold(ctx context.Context, ask store.HoldAsk) (store.HoldAnswer, error) {
	return s.returnRepo.OpenDisputeHold(ctx, ask, s.now())
}

func (s *OrderService) CloseDisputeHold(ctx context.Context, returnID, note string) error {
	return s.returnRepo.CloseDisputeHold(ctx, returnID, note, s.now())
}

func (s *OrderService) ShownDeadline(stage orderv1.UndoStage, ret *store.OrderReturn, u *store.Undo, o store.Order) *time.Time {
	return store.ShownDeadline(stage, ret, u, o, s.now())
}

func mayDisputeNow(row UndoRow, now time.Time) bool {
	if row.Claim == nil {
		return false
	}
	claim := *row.Claim
	claim.Undo = row.Undo
	if open := claim.Holds.Open(); open != nil && open.ConfirmedAt == nil && now.Sub(open.AskedAt) < store.DisputeAgainAfter {
		return false
	}
	return store.MayDispute(row.Input, claim, now) == nil
}
