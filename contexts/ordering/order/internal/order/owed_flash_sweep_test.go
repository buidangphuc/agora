package order_test

import (
	"context"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func (r *holdRig) sweepOwed(t *testing.T, after time.Duration) {
	t.Helper()
	if err := r.svc.SweepOwedFlashReleases(context.Background(), time.Now().Add(after)); err != nil {
		t.Fatal(err)
	}
}

func (r *holdRig) cancelledOwing(t *testing.T, n int) []string {
	t.Helper()
	var ids []string
	for range n {
		o, err := r.orders.CreateOrder(context.Background(), store.Order{
			BuyerID: "b1", SellerID: "s1", PaymentMethod: 1,
			Items: []store.OrderItem{{ListingID: "lst_1", Quantity: 1, UnitPrice: 350000}},
		})
		if err != nil {
			t.Fatal(err)
		}
		cancelWithoutRelease(t, r.orders, o.ID)
		ids = append(ids, o.ID)
	}
	return ids
}

func (r *holdRig) owed(t *testing.T) int {
	t.Helper()
	got, err := r.orders.ListFlashReleaseOwed(context.Background(), time.Now().Add(time.Hour), store.FlashReleaseCursor{}, 1000)
	if err != nil {
		t.Fatal(err)
	}
	return len(got)
}

func TestReservationSweepMakesNoFlashCallForCancelledOrders(t *testing.T) {
	r := newHoldRig(t)
	r.cancelledOwing(t, 1)
	r.sweep(t, time.Hour)
	if ids := r.flash.releasedIDs(); len(ids) != 0 {
		t.Fatalf("the stock sweep must not wait for promotion on owed cancels, it called %v", ids)
	}
}

func TestOwedFlashSweepHandlesOneBatchPerTick(t *testing.T) {
	r := newHoldRig(t)
	r.cancelledOwing(t, 103)
	r.sweepOwed(t, time.Hour)
	if n := len(r.flash.releasedIDs()); n != 100 {
		t.Fatalf("first tick made %d releases, want one batch of 100", n)
	}
	r.sweepOwed(t, time.Hour)
	if n := len(r.flash.releasedIDs()); n != 103 || r.owed(t) != 0 {
		t.Fatalf("second tick: %d releases in total and %d owed, want 103 and 0", n, r.owed(t))
	}
}

func TestOwedFlashSweepStopsAtTheFirstTransportFailure(t *testing.T) {
	for name, down := range map[string]error{
		"unavailable":       status.Error(codes.Unavailable, "promotion down"),
		"deadline exceeded": status.Error(codes.DeadlineExceeded, "promotion hangs"),
		"local deadline":    context.DeadlineExceeded,
	} {
		t.Run(name, func(t *testing.T) {
			r := newHoldRig(t)
			r.cancelledOwing(t, 3)
			r.flash.releaseFn = func(*promotionv1.ReleaseFlashSaleStockRequest) error { return down }
			r.sweepOwed(t, time.Hour)
			if n := len(r.flash.releasedIDs()); n != 1 {
				t.Fatalf("a tick must stop at the first transport failure, made %d calls", n)
			}
			r.flash.releaseFn = nil
			r.sweepOwed(t, time.Hour)
			r.sweepOwed(t, time.Hour)
			if n := r.owed(t); n != 0 {
				t.Fatalf("%d orders still owe a release after promotion came back", n)
			}
		})
	}
}

func TestOwedFlashSweepIsNotStarvedByRefusedReleases(t *testing.T) {
	r := newHoldRig(t)
	refused := map[string]bool{}
	for _, id := range r.cancelledOwing(t, 100) {
		refused[id+":lst_1:"] = true
	}
	r.cancelledOwing(t, 1)
	r.flash.releaseFn = func(req *promotionv1.ReleaseFlashSaleStockRequest) error {
		if refused[req.GetReservationId()] {
			return status.Error(codes.Internal, "refused")
		}
		return nil
	}
	r.sweepOwed(t, time.Hour)
	r.sweepOwed(t, time.Hour)
	if n := r.owed(t); n != 100 {
		t.Fatalf("%d orders owe a release, want the newer order settled behind 100 refused ones", n)
	}
	r.flash.releaseFn = nil
	r.sweepOwed(t, time.Hour)
	if n := r.owed(t); n != 0 {
		t.Fatalf("%d orders owe a release, want the refused ones retried after the last page", n)
	}
}

func TestCancelMarksOnlyOrdersThatTookAFlashHold(t *testing.T) {
	r := newHoldRig(t)
	flash := r.placed(t)
	cancelWithoutRelease(t, r.orders, flash.ID)
	if n := r.owed(t); n != 1 {
		t.Fatalf("a cancelled flash order owes its release: %d marked, want 1", n)
	}

	regular := newHoldRig(t)
	regular.flash.sales = nil
	regular.domain.listings = map[string]*listingv1.Listing{
		"lst_1": {Id: "lst_1", Price: 350000, SellerId: "s1", Stock: 10},
		"lst_2": {Id: "lst_2", Price: 150000, SellerId: "s1", Stock: 10},
	}
	o := regular.placed(t)
	cancelWithoutRelease(t, regular.orders, o.ID)
	if n := regular.owed(t); n != 0 {
		t.Fatalf("an order placed without a flash hold owes nothing: %d marked", n)
	}
}

func TestCancelCallsPromotionOnlyForAnOwedFlashRelease(t *testing.T) {
	regular := newHoldRig(t)
	regular.flash.sales = nil
	regular.domain.listings = map[string]*listingv1.Listing{
		"lst_1": {Id: "lst_1", Price: 350000, SellerId: "s1", Stock: 10},
		"lst_2": {Id: "lst_2", Price: 150000, SellerId: "s1", Stock: 10},
	}
	o := regular.placed(t)
	if _, err := regular.svc.CancelOrder(context.Background(), o.ID); err != nil {
		t.Fatal(err)
	}
	if ids := regular.flash.releasedIDs(); len(ids) != 0 {
		t.Fatalf("an order placed without a flash hold made %d promotion calls: %v", len(ids), ids)
	}

	unknown := newHoldRig(t)
	o, err := unknown.orders.CreateOrder(context.Background(), store.Order{
		BuyerID: "b1", SellerID: "s1", PaymentMethod: 1,
		Items: []store.OrderItem{{ListingID: "lst_1", Quantity: 1, UnitPrice: 350000}},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := unknown.svc.CancelOrder(context.Background(), o.ID); err != nil {
		t.Fatal(err)
	}
	if ids := unknown.flash.releasedIDs(); len(ids) != 1 {
		t.Fatalf("an order not known to hold flash units must release them, made calls %v", ids)
	}
}
