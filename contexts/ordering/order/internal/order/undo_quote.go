package order

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type Quote struct {
	Undo                    store.Undo
	Asked                   int64
	GoodsLeft, ShippingLeft int64
	Lines                   []QuoteLine
	ClaimLimit              int64
	GoodsBlocked            bool
}

type QuoteLine struct {
	ItemID         string
	Quantity, Left int32
	GoodsValue     int64
}

func newClaimQuote(q Quote, in store.UndoInput, asked []store.ClaimLine) Quote {
	free := in.Free("")
	for i, item := range in.Order.Items {
		line := QuoteLine{ItemID: item.ID, Left: free[i]}
		for _, a := range asked {
			if a.ItemID == item.ID {
				line.Quantity = a.Quantity
			}
		}
		for _, u := range q.Undo.Lines {
			if u.ItemID == item.ID {
				line.GoodsValue = u.GoodsValue
			}
		}
		q.Lines = append(q.Lines, line)
	}
	q.ClaimLimit, q.GoodsBlocked = in.ClaimLimit(), in.ClaimedWithoutGoods()
	return q
}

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

// ReturnWindowError is ErrReturnWindowClosed with the window and, when the order is completed, its end.
type ReturnWindowError struct {
	Window time.Duration
	EndsAt *time.Time
}

func (e *ReturnWindowError) Error() string { return ErrReturnWindowClosed.Error() }

func (e *ReturnWindowError) Unwrap() error { return ErrReturnWindowClosed }

func (s *OrderService) claimRefusal(err error, o store.Order) error {
	if errors.Is(err, ErrReturnWindowClosed) {
		return &ReturnWindowError{Window: s.returnWindow, EndsAt: o.ReturnWindowEndsAt}
	}
	return err
}

func quoted(in store.UndoInput, ask store.UndoAsk, d store.DecidedUndo) Quote {
	q := Quote{Undo: d.Undo, Asked: d.AskedValue}
	q.GoodsLeft, q.ShippingLeft = in.Left(ask)
	return q
}

func (s *OrderService) QuoteNewReturn(in store.UndoInput, ask store.ClaimAsk) (Quote, error) {
	now := s.now()
	onlyLeft := len(ask.Lines) == 0 && ask.Amount == 0
	if !onlyLeft {
		if err := ask.CheckContent(); err != nil {
			return Quote{}, err
		}
	}
	if err := store.CheckReturnable(in.Order, now); err != nil {
		if errors.Is(err, store.ErrOrderNotReturnable) {
			return Quote{}, fmt.Errorf("%w: status %v", ErrOrderCannotBeReturned, in.Order.Status)
		}
		return Quote{}, s.claimRefusal(claimError(err), in.Order)
	}
	if onlyLeft {
		left := quoted(in, store.UndoAsk{Return: &store.OrderReturn{}}, store.DecidedUndo{})
		return newClaimQuote(left, in, nil), nil
	}
	claim, err := store.PlanClaim(in, ask, now)
	if err != nil {
		return Quote{}, s.claimRefusal(claimError(err), in.Order)
	}
	q, err := quotedClaim(in, &claim)
	if err != nil {
		return Quote{}, err
	}
	return newClaimQuote(q, in, claim.Lines), nil
}

func quotedClaim(in store.UndoInput, claim *store.OrderReturn) (Quote, error) {
	award := store.FullAward(in, *claim, orderv1.UndoActor_UNDO_ACTOR_SELLER)
	ask := store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Return: claim, Award: &award}
	d, err := store.PlanDecision(in, ask)
	if err != nil {
		return Quote{}, err
	}
	return quoted(in, ask, d), nil
}

func (s *OrderService) QuoteReturn(in store.UndoInput, returnID string) (Quote, error) {
	claim := in.Claim(returnID)
	if claim == nil {
		return Quote{}, store.ErrReturnNotFound
	}
	if in.Order.Status == store.OrderStatusCancelled ||
		claim.Status != store.ReturnStatusPending && claim.Status != store.ReturnStatusApproved {
		return Quote{}, fmt.Errorf("%w: the refund of this return cannot be decided", ErrInvalidReturnStatus)
	}
	return quotedClaim(in, claim)
}

func (s *OrderService) QuoteGoodwill(in store.UndoInput, g store.Goodwill) (Quote, error) {
	ask := store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Goodwill: &g, At: s.now()}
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
