package order_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
)

type cancelFaultRig struct {
	domain *upstreamtest.Domain
	orders *fake.InMemoryOrderRepository
	sagas  *faultySagas
	promo  *msPromo
	flash  *holdFake
	svc    *order.OrderService
}

func newCancelFaultRig(t *testing.T, reservations ...store.Reservation) *cancelFaultRig {
	t.Helper()
	ctx := context.Background()
	r := &cancelFaultRig{
		domain: upstreamtest.NewDomain(map[string]int32{"lst_1": 10}),
		orders: fake.NewInMemoryOrderRepository(), sagas: newFaultySagas(),
		promo: newMsPromo(nil), flash: &holdFake{},
	}
	r.svc = newSvc(t, r.orders, nil, nil, nil, r.domain, nil, nil,
		order.WithSagaRepository(r.sagas), order.WithPromotionClient(r.promo), order.WithOrderFlashSaleClient(r.flash),
		order.WithReleaseRetry(time.Second, 1, time.Millisecond))
	if _, err := r.orders.CreateOrder(ctx, store.Order{
		ID: "ord_1", VoucherCode: "SHOPA", PaymentMethod: onlineMethod,
		Items: []store.OrderItem{{ListingID: "lst_1", Quantity: 2}},
	}); err != nil {
		t.Fatal(err)
	}
	for _, res := range reservations {
		res.SagaID, res.ListingID, res.Quantity, res.OrderID = "saga_1", "lst_1", 2, "ord_1"
		if _, err := r.domain.ReserveStock(ctx, reserveReq(res)); err != nil {
			t.Fatal(err)
		}
		if _, err := r.sagas.CreateReservation(ctx, res); err != nil {
			t.Fatal(err)
		}
	}
	return r
}

func (r *cancelFaultRig) cancel(t *testing.T) order.CancelResult {
	t.Helper()
	got, err := r.svc.CancelOrder(context.Background(), "ord_1")
	if err != nil {
		t.Fatalf("a won cancel failed: %v", err)
	}
	if got.Status != store.OrderStatusCancelled {
		t.Fatalf("status = %d, want cancelled", got.Status)
	}
	if ids := r.promo.released; len(ids) != 1 {
		t.Errorf("voucher releases = %v, want one", ids)
	}
	if ids := r.flash.releasedIDs(); len(ids) != 1 {
		t.Errorf("flash releases = %v, want one", ids)
	}
	return got
}

func (r *cancelFaultRig) sweep(t *testing.T) {
	t.Helper()
	if _, err := r.svc.SweepExpiredReservations(context.Background(), time.Now().Add(2*time.Second)); err != nil {
		t.Fatal(err)
	}
}

func (r *cancelFaultRig) requireReservation(t *testing.T, id string, want store.ReservationStatus) {
	t.Helper()
	if got, err := r.sagas.GetReservation(context.Background(), id); err != nil || got.Status != want {
		t.Errorf("reservation %s = %d (%v), want %d", id, got.Status, err, want)
	}
}

func TestCancelSucceedsWhenItsReservationsCannotBeRead(t *testing.T) {
	r := newCancelFaultRig(t, store.Reservation{ID: "res_1", Status: store.ReservationStatusCommitted})
	r.sagas.listByOrder = errStoreDown

	if got := r.cancel(t); !got.ReleasePending {
		t.Error("the release is not reported as pending")
	}
	if r.domain.Calls.Release != 0 || r.domain.Stock("lst_1") != 8 {
		t.Errorf("release calls %d, stock %d; want 0 and 8", r.domain.Calls.Release, r.domain.Stock("lst_1"))
	}
}

func TestCancelSucceedsWhenAFailedReleaseCannotBeParked(t *testing.T) {
	r := newCancelFaultRig(t, store.Reservation{ID: "res_1", Status: store.ReservationStatusCommitted})
	r.domain.ReleaseErr = func(string) error { return status.Error(codes.Unavailable, "listing down") }
	r.sagas.mark[store.ReservationStatusReleaseFailed] = errStoreDown

	if got := r.cancel(t); !got.ReleasePending {
		t.Error("the release is not reported as pending")
	}
	r.requireReservation(t, "res_1", store.ReservationStatusCommitted)

	r.domain.ReleaseErr = nil
	delete(r.sagas.mark, store.ReservationStatusReleaseFailed)
	for range 2 {
		r.sweep(t)
		if got := r.domain.Stock("lst_1"); got != 10 {
			t.Fatalf("stock after a sweep = %d, want 10", got)
		}
	}
	r.requireReservation(t, "res_1", store.ReservationStatusReleased)
}

func TestReleasedStockThatCouldNotBeRecordedIsNotReturnedTwice(t *testing.T) {
	r := newCancelFaultRig(t, store.Reservation{ID: "res_1", Status: store.ReservationStatusCommitted})
	r.sagas.mark[store.ReservationStatusReleased] = errStoreDown

	if got := r.cancel(t); got.ReleasePending {
		t.Error("the stock is back but the release is reported as pending")
	}
	delete(r.sagas.mark, store.ReservationStatusReleased)
	r.sweep(t)
	if got := r.domain.Stock("lst_1"); got != 10 {
		t.Errorf("stock = %d, want 10", got)
	}
	r.requireReservation(t, "res_1", store.ReservationStatusReleased)
}

func TestCancelReleasesOnlyReservationsThatHoldStock(t *testing.T) {
	r := newCancelFaultRig(t,
		store.Reservation{ID: "returned", Status: store.ReservationStatusReleased},
		store.Reservation{ID: "refused", Status: store.ReservationStatusFailed},
		store.Reservation{ID: "held", Status: store.ReservationStatusCommitted},
		store.Reservation{ID: "parked", Status: store.ReservationStatusReleaseFailed})
	var asked []string
	r.domain.ReleaseErr = func(id string) error {
		asked = append(asked, id)
		return nil
	}

	if got := r.cancel(t); got.ReleasePending {
		t.Error("the release is reported as pending")
	}
	slices.Sort(asked)
	if want := []string{"held", "parked"}; !slices.Equal(asked, want) {
		t.Errorf("released %v, want %v", asked, want)
	}
}

func TestCancelOfAnOrderWithoutReservationsIsComplete(t *testing.T) {
	r := newCancelFaultRig(t)
	if got := r.cancel(t); got.ReleasePending || r.domain.Calls.Release != 0 {
		t.Errorf("release pending %v after %d calls, want a complete cancel without calls", got.ReleasePending, r.domain.Calls.Release)
	}
}
