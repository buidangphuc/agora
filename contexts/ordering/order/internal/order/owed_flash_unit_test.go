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
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type owedFlashRig struct {
	orders *faultyOrders
	flash  *holdFake
	svc    *order.OrderService
}

func newOwedFlashRig(t *testing.T) *owedFlashRig {
	t.Helper()
	r := &owedFlashRig{orders: newFaultyOrders(), flash: &holdFake{}}
	r.svc = newSvc(t, r.orders, nil, nil, nil, nil, nil,
		order.WithOrderFlashSaleClient(r.flash), order.WithReleaseRetry(time.Second, 1, time.Millisecond))
	return r
}

func (r *owedFlashRig) place(t *testing.T, id string, listings ...string) {
	t.Helper()
	o := store.Order{ID: id}
	for _, l := range listings {
		o.Items = append(o.Items, store.OrderItem{ListingID: l, Quantity: 1})
	}
	if _, err := r.orders.CreateOrder(context.Background(), o); err != nil {
		t.Fatal(err)
	}
}

func (r *owedFlashRig) failRelease(id string, code codes.Code) {
	r.flash.releaseFn = func(req *promotionv1.ReleaseFlashSaleStockRequest) error {
		if req.GetReservationId() == id {
			return status.Error(code, "release")
		}
		return nil
	}
}

func (r *owedFlashRig) sweep(t *testing.T, after time.Duration) []string {
	t.Helper()
	r.flash.released = nil
	if err := r.svc.SweepOwedReleases(context.Background(), time.Now().Add(after)); err != nil {
		t.Fatal(err)
	}
	return r.flash.releasedIDs()
}

func (r *owedFlashRig) requireOwed(t *testing.T, want ...string) {
	t.Helper()
	owed, err := r.orders.ListFlashReleaseOwed(context.Background(), time.Now().Add(time.Hour), store.OwedReleaseCursor{}, 100)
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, o := range owed {
		got = append(got, o.ID)
	}
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Errorf("orders owing a flash release = %v, want %v", got, want)
	}
}

func requireReleases(t *testing.T, got []string, want ...string) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("flash releases = %v, want %v", got, want)
	}
}

func TestCancelledOrderOwesItsFlashReleasesUntilAllSucceed(t *testing.T) {
	r := newOwedFlashRig(t)
	r.place(t, "o1", "a", "b", "c")
	r.failRelease("o1:a:", codes.Internal)

	if _, err := r.svc.CancelOrder(context.Background(), "o1"); err != nil {
		t.Fatal(err)
	}
	requireReleases(t, r.flash.releasedIDs(), "o1:a:", "o1:b:", "o1:c:")
	r.requireOwed(t, "o1")

	requireReleases(t, r.sweep(t, 0))
	r.requireOwed(t, "o1")

	r.flash.releaseFn = nil
	requireReleases(t, r.sweep(t, 2*time.Second), "o1:a:", "o1:b:", "o1:c:")
	r.requireOwed(t)
}

func TestOwedFlashSweepStopsOnlyWhenPromotionDoesNotAnswer(t *testing.T) {
	for _, tc := range []struct {
		code     codes.Code
		released []string
		owed     []string
	}{
		{codes.Internal, []string{"o1:a:", "o1:b:", "o1:c:", "o2:a:"}, []string{"o1"}},
		{codes.NotFound, []string{"o1:a:", "o1:b:", "o1:c:", "o2:a:"}, []string{"o1"}},
		{codes.Unavailable, []string{"o1:a:"}, []string{"o1", "o2"}},
		{codes.DeadlineExceeded, []string{"o1:a:"}, []string{"o1", "o2"}},
	} {
		t.Run(tc.code.String(), func(t *testing.T) {
			r := newOwedFlashRig(t)
			r.place(t, "o1", "a", "b", "c")
			r.place(t, "o2", "a")
			cancelWithoutRelease(t, r.orders, "o1")
			cancelWithoutRelease(t, r.orders, "o2")
			r.failRelease("o1:a:", tc.code)

			requireReleases(t, r.sweep(t, time.Hour), tc.released...)
			r.requireOwed(t, tc.owed...)
		})
	}
}

func TestOwedFlashReleaseIsKeptWhenTheItemsCannotBeRead(t *testing.T) {
	r := newOwedFlashRig(t)
	r.place(t, "o1", "a")
	cancelWithoutRelease(t, r.orders, "o1")
	listed, err := r.orders.GetOrder(context.Background(), "o1")
	if err != nil {
		t.Fatal(err)
	}
	listed.Items = nil
	if _, err := r.orders.CreateOrder(context.Background(), listed); err != nil {
		t.Fatal(err)
	}
	r.orders.getErr["o1"] = errStoreDown

	requireReleases(t, r.sweep(t, time.Hour))
	r.requireOwed(t, "o1")
}
