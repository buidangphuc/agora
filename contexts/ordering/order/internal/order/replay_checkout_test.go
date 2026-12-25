package order_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
)

type replaySagas struct {
	*fake.InMemorySagaRepository
	listErr error
}

func (s *replaySagas) ListReservationsBySaga(ctx context.Context, id string) ([]store.Reservation, error) {
	if s.listErr != nil {
		return nil, s.listErr
	}
	out, err := s.InMemorySagaRepository.ListReservationsBySaga(ctx, id)
	slices.SortFunc(out, func(a, b store.Reservation) int { return strings.Compare(b.ListingID, a.ListingID) })
	return out, err
}

type replayCart struct {
	*fake.InMemoryCartRepository
	getErr    error
	removeErr error
}

func (c *replayCart) GetCart(ctx context.Context, userID string) ([]store.CartItem, error) {
	if c.getErr != nil {
		return nil, c.getErr
	}
	return c.InMemoryCartRepository.GetCart(ctx, userID)
}

func (c *replayCart) RemoveItems(ctx context.Context, userID string, ids []string) error {
	if c.removeErr != nil {
		return c.removeErr
	}
	return c.InMemoryCartRepository.RemoveItems(ctx, userID, ids)
}

type replayRig struct {
	domain *upstreamtest.Domain
	orders *faultyOrders
	sagas  *replaySagas
	cart   *replayCart
	svc    *order.OrderService
}

func newReplayRig(t *testing.T) *replayRig {
	t.Helper()
	r := &replayRig{
		domain: upstreamtest.NewDomain(map[string]int32{"a1": 9, "a2": 9, "b1": 9, "b2": 9, "new": 9}),
		orders: newFaultyOrders(),
		sagas:  &replaySagas{InMemorySagaRepository: fake.NewInMemorySagaRepository()},
		cart:   &replayCart{InMemoryCartRepository: fake.NewInMemoryCartRepository()},
	}
	r.svc = newSvc(t, r.orders, r.cart, nil, nil, r.domain, nil, nil,
		order.WithSagaRepository(r.sagas),
		order.WithOrderPlacer(fake.NewInMemoryOrderPlacer(r.orders.InMemoryOrderRepository, r.sagas.InMemorySagaRepository)))
	for _, l := range []string{"a1", "a2", "b1", "b2"} {
		r.add(t, l, "s"+l[:1])
	}
	return r
}

func (r *replayRig) add(t *testing.T, listing, seller string) {
	t.Helper()
	if _, err := r.cart.AddItem(context.Background(), store.CartItem{UserID: "buyer_1", ListingID: listing, SellerID: seller, Quantity: 1, UnitPrice: 1000}); err != nil {
		t.Fatal(err)
	}
}

func (r *replayRig) checkout() ([]store.Order, error) {
	return r.svc.CreateOrdersFromCart(context.Background(), "buyer_1", addr(), nil, 1, "", order.WithIdempotencyKey("K1"))
}

func (r *replayRig) placed(t *testing.T) []store.Order {
	t.Helper()
	got, err := r.checkout()
	if err != nil || len(got) != 2 {
		t.Fatalf("first checkout = %d orders (%v), want 2", len(got), err)
	}
	return got
}

func (r *replayRig) requireNoNewCheckout(t *testing.T, orders, reserves int) {
	t.Helper()
	os, err := r.orders.ListBuyerOrders(context.Background(), "buyer_1", 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(os) != orders || r.domain.Calls.Reserve != reserves {
		t.Fatalf("orders %d, reserve calls %d; want %d and %d", len(os), r.domain.Calls.Reserve, orders, reserves)
	}
}

func TestReplayReturnsEachRecordedOrderOnceSortedBySeller(t *testing.T) {
	r := newReplayRig(t)
	first := r.placed(t)
	r.add(t, "new", "sa")

	got, err := r.checkout()

	if err != nil || !slices.Equal(ids(got), ids(first)) {
		t.Fatalf("replay = %v (%v), want %v", ids(got), err, ids(first))
	}
	if got[0].SellerID != "sa" || got[1].SellerID != "sb" {
		t.Fatalf("sellers = %s, %s; want sa, sb", got[0].SellerID, got[1].SellerID)
	}
	r.requireNoNewCheckout(t, 2, 4)
}

func TestReplayThatCannotFindItsOrdersFailsAndStartsNothing(t *testing.T) {
	t.Run("no reservation is bound to an order", func(t *testing.T) {
		r := newReplayRig(t)
		sg, _, err := r.sagas.CreateSaga(context.Background(), store.Saga{BuyerID: "buyer_1", IdempotencyKey: "K1"})
		if err != nil {
			t.Fatal(err)
		}
		if err := r.sagas.UpdateSagaStatus(context.Background(), sg.ID, store.SagaStatusCompleted); err != nil {
			t.Fatal(err)
		}
		if got, err := r.checkout(); err == nil || len(got) != 0 {
			t.Fatalf("replay = %d orders (%v), want an error", len(got), err)
		}
		r.requireNoNewCheckout(t, 0, 0)
	})
	t.Run("reservations cannot be read", func(t *testing.T) {
		r := newReplayRig(t)
		r.placed(t)
		r.add(t, "new", "sa")
		r.sagas.listErr = errStoreDown
		if got, err := r.checkout(); !errors.Is(err, errStoreDown) || got != nil {
			t.Fatalf("replay = %d orders (%v), want the store error", len(got), err)
		}
		r.requireNoNewCheckout(t, 2, 4)
	})
	t.Run("one of two orders cannot be read", func(t *testing.T) {
		r := newReplayRig(t)
		r.orders.getErr[r.placed(t)[0].ID] = errStoreDown
		if got, err := r.checkout(); !errors.Is(err, errStoreDown) || got != nil {
			t.Fatalf("replay = %d orders (%v), want the store error and no partial list", len(got), err)
		}
		r.requireNoNewCheckout(t, 2, 4)
	})
}

func TestReplaySucceedsWhenTheCartCannotBeRead(t *testing.T) {
	r := newReplayRig(t)
	first := r.placed(t)
	r.cart.getErr = errStoreDown

	got, err := r.checkout()

	if err != nil || !slices.Equal(ids(got), ids(first)) {
		t.Fatalf("replay = %v (%v), want %v", ids(got), err, ids(first))
	}
}

func TestReplayClearsOnlyTheCheckedOutLines(t *testing.T) {
	r := newReplayRig(t)
	r.cart.removeErr = errStoreDown
	r.placed(t)
	r.cart.removeErr = nil
	r.add(t, "new", "sa")

	if _, err := r.checkout(); err != nil {
		t.Fatal(err)
	}

	left, err := r.cart.GetCart(context.Background(), "buyer_1")
	if err != nil {
		t.Fatal(err)
	}
	if len(left) != 1 || left[0].ListingID != "new" {
		t.Fatalf("cart holds %d lines after the replay, want only the new one", len(left))
	}
}
