package order_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type holdRig struct {
	domain *pricedDomain
	orders *store.PostgresOrderRepository
	sagas  *recordingSagaRepo
	flash  *holdFake
	svc    *order.OrderService
}

func newHoldRig(t *testing.T) *holdRig {
	t.Helper()
	pg := newPGOutbox(t.Context(), t)
	r := &holdRig{
		orders: pg.orders(),
		sagas:  &recordingSagaRepo{SagaRepository: pg.sagas()},
		flash: &holdFake{sales: map[string]*promotionv1.GetActiveFlashSaleResponse{
			"lst_1": activeSale("", 350000), "lst_2": activeSale("", 150000),
		}},
		domain: &pricedDomain{
			Domain: upstreamtest.NewDomain(map[string]int32{"lst_1": 10, "lst_2": 10}),
			listings: map[string]*listingv1.Listing{
				"lst_1": {Id: "lst_1", Price: 500000, SellerId: "s1", Stock: 10},
				"lst_2": {Id: "lst_2", Price: 200000, SellerId: "s1", Stock: 10},
			},
		},
	}
	carts := fake.NewInMemoryCartRepository()
	for id, price := range map[string]int64{"lst_1": 350000, "lst_2": 150000} {
		if _, err := carts.AddItem(context.Background(), store.CartItem{
			UserID: "b1", ListingID: id, Quantity: 1, UnitPrice: price, SellerID: "s1", Title: id,
		}); err != nil {
			t.Fatal(err)
		}
	}
	r.svc = newSvc(t, r.orders, carts, nil, nil, r.domain, nil, nil,
		order.WithSagaRepository(r.sagas), order.WithOrderFlashSaleClient(r.flash),
		order.WithReservationTTL(testTTL), order.WithReleaseRetry(time.Second, 1, time.Millisecond))
	return r
}

func (r *holdRig) checkout() ([]store.Order, error) {
	return r.svc.CreateOrdersFromCart(context.Background(), "b1", addr(), nil, 1, "")
}

func (r *holdRig) sweep(t *testing.T, after time.Duration) {
	t.Helper()
	if _, err := r.svc.SweepExpiredReservations(context.Background(), time.Now().Add(after)); err != nil {
		t.Fatal(err)
	}
}

func (r *holdRig) sagaStatus(t *testing.T) store.SagaStatus {
	t.Helper()
	sg, err := r.sagas.GetSaga(context.Background(), r.sagas.lastSagaID())
	if err != nil {
		t.Fatal(err)
	}
	return sg.Status
}

func (r *holdRig) failReleasesOf(listing string) {
	r.flash.releaseFn = func(req *promotionv1.ReleaseFlashSaleStockRequest) error {
		if strings.Contains(req.GetReservationId(), listing) {
			return status.Error(codes.Unavailable, "promotion down")
		}
		return nil
	}
}

func releasesOf(ids []string, listing string) int {
	n := 0
	for _, id := range ids {
		if strings.Contains(id, listing) {
			n++
		}
	}
	return n
}

func TestSweepReleasesFlashHoldsCommittedByACrashedCheckout(t *testing.T) {
	r := newHoldRig(t)
	r.domain.CommitErr = func(string) error { panic("crash after the flash commit") }
	func() {
		defer func() { _ = recover() }()
		_, _ = r.checkout()
	}()
	if len(r.flash.committed) != 2 || len(r.flash.releasedIDs()) != 0 {
		t.Fatalf("setup: want 2 committed and no released holds, got %v %v", r.flash.committed, r.flash.releasedIDs())
	}
	r.sweep(t, 2*testTTL)
	got, want := distinctIDs(r.flash.releasedIDs()), distinctIDs(r.flash.committed)
	if !slices.Equal(got, want) {
		t.Fatalf("the sweep must release every committed flash hold: released %v, want %v", got, want)
	}
	if st := r.sagaStatus(t); st != store.SagaStatusCompensated {
		t.Fatalf("saga status %v, want COMPENSATED", st)
	}
}

func TestSweepReleasesAFlashHoldWhenCheckoutCrashesOnTheFirstCommit(t *testing.T) {
	r := newHoldRig(t)
	r.flash.commitFn = func(req *promotionv1.CommitFlashSaleStockRequest) (*promotionv1.CommitFlashSaleStockResponse, error) {
		r.flash.committed = append(r.flash.committed, req.GetReservationId())
		panic("crash right after the first flash commit")
	}
	func() {
		defer func() { _ = recover() }()
		_, _ = r.checkout()
	}()
	if len(r.flash.committed) != 1 || len(r.flash.releasedIDs()) != 0 {
		t.Fatalf("setup: want 1 committed and no released holds, got %v %v", r.flash.committed, r.flash.releasedIDs())
	}
	r.sweep(t, 2*testTTL)
	got, want := distinctIDs(r.flash.releasedIDs()), distinctIDs(r.flash.reserveIDs())
	if len(want) != 2 || !slices.Equal(got, want) {
		t.Fatalf("the sweep must release every hold recorded before the first commit: released %v, want %v", got, want)
	}
	if st := r.sagaStatus(t); st != store.SagaStatusCompensated {
		t.Fatalf("saga status %v, want COMPENSATED", st)
	}
}

func TestFailedFlashReleaseKeepsTheSagaPendingUntilTheSweepReleasesIt(t *testing.T) {
	r := newHoldRig(t)
	r.domain.CommitErr = func(string) error { return errors.New("domain down") }
	r.failReleasesOf("lst_1")
	if _, err := r.checkout(); err == nil {
		t.Fatal("checkout must fail")
	}
	if st := r.sagaStatus(t); st != store.SagaStatusPending {
		t.Fatalf("a flash hold is still owed: saga status %v, want PENDING", st)
	}
	r.sweep(t, 2*testTTL)
	if st := r.sagaStatus(t); st != store.SagaStatusPending {
		t.Fatalf("promotion is still down: saga status %v, want PENDING", st)
	}
	r.flash.releaseFn = nil
	r.sweep(t, 2*testTTL)
	if st := r.sagaStatus(t); st != store.SagaStatusCompensated {
		t.Fatalf("saga status %v, want COMPENSATED", st)
	}
	ids := r.flash.releasedIDs()
	if releasesOf(ids, "lst_1") != 3 || releasesOf(ids, "lst_2") != 1 {
		t.Fatalf("only the owed hold is retried: %v", ids)
	}
}

func TestSweepNeverReleasesFlashHoldsOfAPlacedOrder(t *testing.T) {
	r := newHoldRig(t)
	if _, err := r.checkout(); err != nil {
		t.Fatal(err)
	}
	r.sweep(t, 24*time.Hour)
	if ids := r.flash.releasedIDs(); len(ids) != 0 {
		t.Fatalf("a placed order keeps its flash units, released %v", ids)
	}
}

func (r *holdRig) placed(t *testing.T) store.Order {
	t.Helper()
	got, err := r.checkout()
	if err != nil || len(got) != 1 {
		t.Fatalf("checkout: %v", err)
	}
	return got[0]
}

func TestSweepRetriesAFlashReleaseThatFailedDuringCancel(t *testing.T) {
	r := newHoldRig(t)
	o := r.placed(t)
	r.failReleasesOf("lst_1")
	if res, err := r.svc.CancelOrder(context.Background(), o.ID); err != nil || res.Status != store.OrderStatusCancelled {
		t.Fatalf("a failed flash release never fails the cancel: %v %+v", err, res)
	}
	held := order.FlashReservationID(o.ID, "lst_1", "")
	r.sweepOwed(t, time.Hour)
	r.flash.releaseFn = nil
	before := len(r.flash.releasedIDs())
	r.sweepOwed(t, time.Hour)
	if ids := r.flash.releasedIDs()[before:]; !slices.Contains(ids, held) {
		t.Fatalf("the sweep must retry the release of %s, got %v", held, ids)
	}
	settled := len(r.flash.releasedIDs())
	r.sweepOwed(t, 2*time.Hour)
	if n := len(r.flash.releasedIDs()); n != settled {
		t.Fatalf("a settled order must not be released again: %d calls, want %d", n, settled)
	}
}

func TestSweepReleasesFlashHoldsOfACancelThatCrashed(t *testing.T) {
	r := newHoldRig(t)
	o := r.placed(t)
	cancelWithoutRelease(t, r.orders, o.ID)
	r.sweepOwed(t, 0)
	if ids := r.flash.releasedIDs(); len(ids) != 0 {
		t.Fatalf("the sweep must not race a cancel that is still releasing: %v", ids)
	}
	r.sweepOwed(t, time.Hour)
	if ids := r.flash.releasedIDs(); releasesOf(ids, "lst_1") != 1 || releasesOf(ids, "lst_2") != 1 {
		t.Fatalf("want both flash holds released once, got %v", ids)
	}
}

func TestSweepDoesNotRepeatASuccessfulCancelRelease(t *testing.T) {
	r := newHoldRig(t)
	o := r.placed(t)
	if _, err := r.svc.CancelOrder(context.Background(), o.ID); err != nil {
		t.Fatal(err)
	}
	r.sweepOwed(t, time.Hour)
	if ids := r.flash.releasedIDs(); len(ids) != 2 {
		t.Fatalf("want one release per item, got %v", ids)
	}
}
