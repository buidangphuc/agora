package order

import (
	"context"
	"errors"
	"fmt"
	"slices"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// Quote is what a refund would give back now.
type Quote struct {
	Undo                    store.Undo
	Asked                   int64
	GoodsLeft, ShippingLeft int64
}

// ReadUndoInput reads an order with its claims and undos in one snapshot.
func (s *OrderService) ReadUndoInput(ctx context.Context, orderID string) (store.UndoInput, error) {
	r, ok := s.orderRepo.(store.UndoReader)
	if !ok {
		return store.UndoInput{}, errors.New("order repository does not support undo reads")
	}
	return r.ReadUndoInput(ctx, orderID)
}

func claimError(err error) error {
	switch {
	case errors.Is(err, store.ErrReturnExceedsRemainder):
		return fmt.Errorf("%w: %w", ErrInvalidRefundAmount, err)
	case errors.Is(err, store.ErrNoReturnableRemainder):
		return ErrNothingToReturn
	case errors.Is(err, store.ErrOrderNotReturnable):
		return ErrOrderCannotBeReturned
	case errors.Is(err, store.ErrReturnWindowClosed):
		return ErrReturnWindowClosed
	}
	return err
}

func quoted(in store.UndoInput, ask store.UndoAsk, d store.DecidedUndo) Quote {
	q := Quote{Undo: d.Undo, Asked: d.AskedValue}
	q.GoodsLeft, q.ShippingLeft = in.Left(ask)
	return q
}

// QuoteNewReturn quotes the refund of a claim that the buyer has not made yet.
func (s *OrderService) QuoteNewReturn(in store.UndoInput, amount int64) (Quote, error) {
	now := s.now()
	if err := store.CheckReturnable(in.Order, now); err != nil {
		if errors.Is(err, store.ErrOrderNotReturnable) {
			return Quote{}, fmt.Errorf("%w: status %v", ErrOrderCannotBeReturned, in.Order.Status)
		}
		return Quote{}, claimError(err)
	}
	claim, err := store.PlanClaim(in, amount, now)
	if err != nil {
		return Quote{}, claimError(err)
	}
	ask := store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Return: &claim}
	d, err := store.PlanDecision(in, ask)
	if err != nil {
		return Quote{}, err
	}
	return quoted(in, ask, d), nil
}

// QuoteReturn quotes the refund of an open claim, decided now.
func (s *OrderService) QuoteReturn(in store.UndoInput, returnID string) (Quote, error) {
	claim := in.Claim(returnID)
	if claim == nil {
		return Quote{}, store.ErrReturnNotFound
	}
	if in.Order.Status == store.OrderStatusCancelled ||
		claim.Status != store.ReturnStatusPending && claim.Status != store.ReturnStatusApproved {
		return Quote{}, fmt.Errorf("%w: the refund of this return cannot be decided", ErrInvalidReturnStatus)
	}
	ask := store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Return: claim}
	d, err := store.PlanDecision(in, ask)
	if err != nil {
		return Quote{}, err
	}
	return quoted(in, ask, d), nil
}

// QuoteGoodwill quotes a goodwill refund; without an amount it says only what is left.
func (s *OrderService) QuoteGoodwill(in store.UndoInput, g store.Goodwill) (Quote, error) {
	ask := store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Goodwill: &g}
	if g.Goods == 0 && g.Shipping == 0 {
		if err := store.CheckGoodwill(in.Order, g, 0, 0); err != nil {
			return Quote{}, err
		}
		return quoted(in, ask, store.DecidedUndo{}), nil
	}
	d, _, err := store.PlanGoodwill(in, ask.Actor, g, s.now())
	if err != nil {
		return Quote{}, err
	}
	return quoted(in, ask, d), nil
}

// QuoteCancel quotes the refund of a cancel by the buyer.
func (s *OrderService) QuoteCancel(in store.UndoInput) (Quote, error) {
	if !slices.Contains(cancelFrom, in.Order.Status) {
		return Quote{}, fmt.Errorf("%w: cannot cancel order in status %v", ErrInvalidStatus, in.Order.Status)
	}
	ask := store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_BUYER}
	d, err := store.PlanDecision(in, ask)
	if err != nil {
		return Quote{}, err
	}
	return quoted(in, ask, d), nil
}
