package order_test

import (
	"context"
	"errors"
	"testing"
	"time"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
)

func TestDecideReturnEveryPair(t *testing.T) {
	const (
		fromPending  = "invalid return status transition: pending can only transition to approved or rejected"
		fromApproved = "invalid return status transition: approved can only transition to refund decided or rejected"
		fromRejected = "invalid return status transition: return is already in terminal state 3"
		fromDecided  = "invalid return status transition: return is already in terminal state 6"
		fromUnknown  = "invalid return status transition: unknown return status 9"
	)
	const unknown = store.ReturnStatus(9)
	targets := []store.ReturnStatus{
		store.ReturnStatusUnspecified, store.ReturnStatusPending, store.ReturnStatusApproved,
		store.ReturnStatusRejected, store.ReturnStatusRefundDecided, unknown,
	}
	refusals := map[store.ReturnStatus]string{
		store.ReturnStatusPending:       fromPending,
		store.ReturnStatusApproved:      fromApproved,
		store.ReturnStatusRejected:      fromRejected,
		store.ReturnStatusRefundDecided: fromDecided,
		unknown:                         fromUnknown,
	}
	allowed := map[[2]store.ReturnStatus]bool{
		{store.ReturnStatusPending, store.ReturnStatusApproved}:       true,
		{store.ReturnStatusPending, store.ReturnStatusRejected}:       true,
		{store.ReturnStatusApproved, store.ReturnStatusRefundDecided}: true,
		{store.ReturnStatusApproved, store.ReturnStatusRejected}:      true,
	}
	ctx := context.Background()
	paid := time.Now()
	for from, refusal := range refusals {
		for _, to := range targets {
			orders := fake.NewInMemoryOrderRepository()
			o := store.Order{ID: "o", BuyerID: "b", SellerID: "s", PaidAt: &paid}
			if _, err := orders.CreateOrder(ctx, o); err != nil {
				t.Fatal(err)
			}
			returns := fake.NewInMemoryReturnRepository()
			ret, err := returns.CreateReturn(ctx, store.OrderReturn{OrderID: "o", BuyerID: "b", SellerID: "s", Status: from})
			if err != nil {
				t.Fatal(err)
			}
			_, err = moveReturn(ctx, newSvc(t, orders, nil, returns, nil, nil, nil, nil), ret.ID, to)
			want := from
			if allowed[[2]store.ReturnStatus{from, to}] {
				want = to
				if err != nil {
					t.Errorf("%v -> %v: want success, got %v", from, to, err)
				}
			} else if !errors.Is(err, order.ErrInvalidReturnStatus) || err.Error() != refusal {
				t.Errorf("%v -> %v: got %v, want %q", from, to, err, refusal)
			}
			got, err := returns.GetReturn(ctx, ret.ID)
			if err != nil {
				t.Fatal(err)
			}
			if got.Status != want {
				t.Errorf("%v -> %v: return is %v, want %v", from, to, got.Status, want)
			}
		}
	}
}

func TestReturnTableForEveryActor(t *testing.T) {
	const (
		pending  = store.ReturnStatusPending
		approved = store.ReturnStatusApproved
		rejected = store.ReturnStatusRejected
		refunded = store.ReturnStatusRefundDecided
	)
	type move struct {
		from, to store.ReturnStatus
		actor    order.Actor
	}
	legal := map[move]bool{
		{pending, approved, order.ActorSeller}:   true,
		{pending, rejected, order.ActorSeller}:   true,
		{approved, refunded, order.ActorSeller}:  true,
		{approved, rejected, order.ActorSeller}:  true,
		{pending, approved, order.ActorSystem}:   true,
		{pending, approved, order.ActorDispute}:  true,
		{pending, refunded, order.ActorDispute}:  true,
		{rejected, refunded, order.ActorDispute}: true,
		{approved, refunded, order.ActorDispute}: true,
		{approved, refunded, order.ActorSystem}:  true,
	}
	statuses := []store.ReturnStatus{store.ReturnStatusUnspecified, pending, approved, rejected, refunded}
	for _, actor := range []order.Actor{order.ActorNone, order.ActorBuyer, order.ActorSeller, order.ActorSystem, order.ActorDispute} {
		for _, from := range statuses {
			for _, to := range statuses {
				err := order.CheckReturnTransition(from, to, actor)
				if legal[move{from, to, actor}] {
					if err != nil {
						t.Errorf("%v -> %v by %v: %v", from, to, actor, err)
					}
				} else if !errors.Is(err, order.ErrInvalidReturnStatus) {
					t.Errorf("%v -> %v by %v: got %v, want ErrInvalidReturnStatus", from, to, actor, err)
				}
			}
		}
	}
}

type movingReturns struct {
	*fake.InMemoryReturnRepository
	moves [][2]store.ReturnStatus
}

func (r *movingReturns) TransitionReturn(ctx context.Context, id string, from, to store.ReturnStatus, actor orderv1.UndoActor) (store.OrderReturn, error) {
	r.moves = append(r.moves, [2]store.ReturnStatus{from, to})
	return r.InMemoryReturnRepository.TransitionReturn(ctx, id, from, to, actor)
}

func TestAutoApproveMovesAreInTheReturnTable(t *testing.T) {
	ctx := context.Background()
	returns := &movingReturns{InMemoryReturnRepository: fake.NewInMemoryReturnRepository(store.WithReturnAutoApproveAfter(time.Hour))}
	if _, err := returns.CreateReturn(ctx, store.OrderReturn{OrderID: "o", Status: store.ReturnStatusPending}); err != nil {
		t.Fatal(err)
	}
	n, err := newSvc(t, fake.NewInMemoryOrderRepository(), nil, returns, nil, nil, nil, nil).AutoApproveReturns(ctx, time.Now().Add(2*time.Hour))
	if err != nil || n != 1 || len(returns.moves) != 1 {
		t.Fatalf("approved %d (%v) with moves %v, want one", n, err, returns.moves)
	}
	if err := order.CheckReturnTransition(returns.moves[0][0], returns.moves[0][1], order.ActorSystem); err != nil {
		t.Error(err)
	}
}

func (r *movingReturns) RefundReturn(ctx context.Context, id string, actor orderv1.UndoActor) (store.OrderReturn, error) {
	r.moves = append(r.moves, [2]store.ReturnStatus{store.ReturnStatusApproved, store.ReturnStatusRefundDecided})
	return r.InMemoryReturnRepository.RefundReturn(ctx, id, actor)
}
