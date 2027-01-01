package order

import (
	"cmp"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type UndoRow struct {
	Claim        *store.OrderReturn
	Undo         *store.Undo
	Estimate     *store.Undo
	PartsUnknown bool
	Input        store.UndoInput
}

func (r UndoRow) key() string {
	if r.Undo != nil {
		return r.Undo.ID
	}
	return r.Claim.ID
}

func (r UndoRow) OpenedAt() time.Time {
	if r.Claim != nil {
		return r.Claim.CreatedAt
	}
	return r.Undo.DecidedAt
}

func (s *OrderService) UndoRows(ctx context.Context, in store.UndoInput) ([]UndoRow, error) {
	var rows []UndoRow
	claimed := map[string]bool{}
	for i := range in.Claims {
		claim := &in.Claims[i]
		row := UndoRow{Claim: claim, Undo: claim.Undo, Input: in}
		if claim.Undo != nil {
			claimed[claim.Undo.ID] = true
		} else if claim.Status == store.ReturnStatusPending || claim.Status == store.ReturnStatusApproved {
			award := store.FullAward(in, *claim, orderv1.UndoActor_UNDO_ACTOR_SELLER)
			d, err := store.PlanDecision(in, store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Return: claim, Award: &award})
			switch {
			case errors.Is(err, store.ErrUndoImpossible):
				s.logger.ErrorContext(ctx, "the refund of a return cannot be calculated", "return_id", claim.ID, "error", err)
				row.PartsUnknown = true
			case err != nil:
				return nil, err
			default:
				row.Estimate = &d.Undo
			}
		}
		rows = append(rows, row)
	}
	for i := range in.Undos {
		if !claimed[in.Undos[i].ID] {
			rows = append(rows, UndoRow{Undo: &in.Undos[i]})
		}
	}
	slices.SortFunc(rows, func(a, b UndoRow) int {
		return cmp.Or(b.OpenedAt().Compare(a.OpenedAt()), cmp.Compare(a.key(), b.key()))
	})
	return rows, nil
}

func (s *OrderService) Actions(c store.Caller, row UndoRow, o store.Order) []orderv1.UndoAction {
	now := s.now()
	return store.UndoActions(c, row.Claim, row.Undo, o, !row.PartsUnknown, c.Buyer && mayDisputeNow(row, now), now)
}

func (s *OrderService) OrderActions(c store.Caller, in store.UndoInput) []orderv1.UndoAction {
	return store.OrderActions(c, in, cancelFrom, s.now())
}
