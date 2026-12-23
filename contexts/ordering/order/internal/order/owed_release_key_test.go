package order_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

func (r *holdRig) keyedCheckout(key string) ([]store.Order, error) {
	return r.svc.CreateOrdersFromCart(context.Background(), "b1", addr(), nil, 1, "", order.WithIdempotencyKey(key))
}

func (r *holdRig) failedAttemptOwingAFlashRelease(t *testing.T, key string) string {
	t.Helper()
	r.domain.CommitErr = func(string) error { return errors.New("domain down") }
	r.failReleasesOf("lst_1")
	if _, err := r.keyedCheckout(key); err == nil || errors.Is(err, order.ErrCheckoutInProgress) {
		t.Fatalf("setup: the first attempt must fail on the domain commit, got %v", err)
	}
	r.domain.CommitErr = nil
	return r.sagas.lastSagaID()
}

func (r *holdRig) saga(t *testing.T, id string) store.Saga {
	t.Helper()
	sg, err := r.sagas.GetSaga(context.Background(), id)
	if err != nil {
		t.Fatal(err)
	}
	return sg
}

func TestKeyedRetryRunsWhileAFlashReleaseIsStillOwed(t *testing.T) {
	r := newHoldRig(t)
	failed := r.failedAttemptOwingAFlashRelease(t, "K")
	owed := r.saga(t, failed)
	if owed.Status != store.SagaStatusPending || len(owed.FlashHolds) != 1 {
		t.Fatalf("setup: want a PENDING saga owing one flash hold, got %+v", owed)
	}

	got, err := r.keyedCheckout("K")
	if err != nil || len(got) != 1 {
		t.Fatalf("no order was placed, so the same key must start a new attempt: %v %d", err, len(got))
	}
	if kept := r.saga(t, failed); kept.Status != store.SagaStatusPending || !slices.Equal(kept.FlashHolds, owed.FlashHolds) {
		t.Fatalf("the owed release must stay recorded: %+v, want %v", kept, owed.FlashHolds)
	}

	r.flash.releaseFn = nil
	r.sweep(t, 2*testTTL)
	if sg := r.saga(t, failed); sg.Status != store.SagaStatusCompensated || len(sg.FlashHolds) != 0 {
		t.Fatalf("the sweep must settle the failed attempt: %+v", sg)
	}
	if n := releasesOf(r.flash.releasedIDs(), got[0].ID); n != 0 {
		t.Fatalf("the holds of the placed order were released %d times", n)
	}
	again, err := r.keyedCheckout("K")
	if err != nil || !slices.Equal(ids(again), ids(got)) {
		t.Fatalf("the key now belongs to the placed order: %v %v, want %v", err, ids(again), ids(got))
	}
}

func TestKeyedRetryRunsWhileAVoucherReleaseIsStillOwed(t *testing.T) {
	r := newFulRig(t, nil, "")
	r.promo.bindErr = errPromotionDown
	r.promo.setErrors(nil, errPromotionDown)
	if _, err := r.checkout(shopAndPlatform(), order.WithIdempotencyKey("K")); !errors.Is(err, order.ErrPromotionUnavailable) {
		t.Fatalf("setup: err = %v, want ErrPromotionUnavailable", err)
	}
	failed := r.sagas.lastSagaID()

	got, err := r.checkout(order.WithIdempotencyKey("K"))
	if err != nil || len(got) != 2 {
		t.Fatalf("no order was placed, so the same key must start a new attempt: %v %d", err, len(got))
	}
	if sg := r.sagaOf(t, failed); sg.Status != store.SagaStatusPending || len(sg.VoucherHolds) != 2 {
		t.Fatalf("the owed voucher releases must stay recorded: %+v", sg)
	}
}

type deadlineSagas struct {
	store.SagaRepository
}

func (d deadlineSagas) RecordVoucherHolds(ctx context.Context, id string, holds []string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	return d.SagaRepository.RecordVoucherHolds(ctx, id, holds)
}

func TestKeyedRetryRunsAfterAStockReleaseUsedUpItsBudget(t *testing.T) {
	r := newFulRig(t, func(in store.SagaRepository) store.SagaRepository { return deadlineSagas{in} }, "")
	r.domain.CommitErr = func(string) error { return errors.New("domain down") }
	var slow sync.Once
	r.domain.ReleaseErr = func(string) error {
		slow.Do(func() { time.Sleep(1100 * time.Millisecond) })
		return status.Error(codes.DeadlineExceeded, "domain hangs")
	}
	r.promo.setErrors(nil, errPromotionDown)
	if _, err := r.checkout(shopAndPlatform(), order.WithIdempotencyKey("K")); err == nil || errors.Is(err, order.ErrCheckoutInProgress) {
		t.Fatalf("setup: the first attempt must fail on the domain commit, got %v", err)
	}
	failed := r.sagas.lastSagaID()
	r.domain.CommitErr, r.domain.ReleaseErr = nil, nil

	if sg := r.sagaOf(t, failed); sg.Status != store.SagaStatusPending || len(sg.VoucherHolds) != 2 {
		t.Fatalf("a slow stock release must not lose the owed voucher holds: %+v", sg)
	}
	if got, err := r.checkout(order.WithIdempotencyKey("K")); err != nil || len(got) != 2 {
		t.Fatalf("no order was placed, so the same key must start a new attempt: %v %d", err, len(got))
	}
}

func TestConcurrentKeyedRetriesAndSweepPlaceOneOrder(t *testing.T) {
	r := newHoldRig(t)
	failed := r.failedAttemptOwingAFlashRelease(t, "K")

	const retries = 6
	placed := make([][]store.Order, retries)
	errs := make([]error, retries)
	start := make(chan struct{})
	var wg sync.WaitGroup
	for i := range retries {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			placed[i], errs[i] = r.keyedCheckout("K")
		}()
	}
	wg.Add(1)
	var sweepErr error
	go func() {
		defer wg.Done()
		<-start
		_, sweepErr = r.svc.SweepExpiredReservations(context.Background(), time.Now())
	}()
	close(start)
	wg.Wait()

	if sweepErr != nil {
		t.Fatal(sweepErr)
	}
	wins := 0
	for i, err := range errs {
		switch {
		case err == nil:
			wins++
		case !errors.Is(err, order.ErrCheckoutInProgress):
			t.Fatalf("retry %d: %v", i, err)
		}
	}
	all, err := r.orders.ListBuyerOrders(context.Background(), "b1", 0)
	if err != nil || len(all) != 1 || wins == 0 {
		t.Fatalf("want exactly one order and a winner: %d orders, %d wins, %v", len(all), wins, err)
	}
	for i, os := range placed {
		if errs[i] == nil && (len(os) != 1 || os[0].ID != all[0].ID) {
			t.Fatalf("retry %d returned %v, want %s", i, ids(os), all[0].ID)
		}
	}
	if sg := r.saga(t, failed); len(sg.FlashHolds) != 1 {
		t.Fatalf("the owed release must stay recorded: %+v", sg)
	}
}

type lookupDownOrders struct {
	*fake.InMemoryOrderRepository
}

func (lookupDownOrders) GetOrder(context.Context, string) (store.Order, error) {
	return store.Order{}, errors.New("order_db lookup failed")
}

func TestUnknownPlacementKeepsTheIdempotencyKey(t *testing.T) {
	r := newKeyedRig(t)
	r.addToCart(t, "buyer_1")
	placer := faultyPlacer{inner: fake.NewInMemoryOrderPlacer(r.orders, r.sagas), mode: "before"}
	r.svc = newSvc(t, lookupDownOrders{r.orders}, r.carts, nil, nil, r.domain, nil, nil,
		order.WithSagaRepository(r.sagas), order.WithOrderPlacer(placer))

	if _, err := r.checkout("buyer_1", "K"); !errors.Is(err, order.ErrPlacementUnknown) {
		t.Fatalf("err = %v, want ErrPlacementUnknown", err)
	}
	if _, err := r.checkout("buyer_1", "K"); !errors.Is(err, order.ErrCheckoutInProgress) {
		t.Fatalf("an unknown outcome must keep the key: err = %v, want ErrCheckoutInProgress", err)
	}
	if n := r.domain.Calls.Release; n != 0 {
		t.Fatalf("nothing may be released while the outcome is unknown, got %d releases", n)
	}
}

type unrecordedFlashSagas struct {
	store.SagaRepository
}

func (unrecordedFlashSagas) RecordFlashHolds(context.Context, string, []string) error {
	return errors.New("order_db write failed")
}

func TestUnrecordedOwedReleaseKeepsTheIdempotencyKey(t *testing.T) {
	r := newHoldRig(t)
	r.sagas.SagaRepository = unrecordedFlashSagas{r.sagas.SagaRepository}
	r.flash.releaseFn = func(*promotionv1.ReleaseFlashSaleStockRequest) error {
		return status.Error(codes.Unavailable, "promotion down")
	}
	if _, err := r.keyedCheckout("K"); err == nil {
		t.Fatal("checkout must fail when its flash holds cannot be recorded")
	}
	if _, err := r.keyedCheckout("K"); !errors.Is(err, order.ErrCheckoutInProgress) {
		t.Fatalf("a release that is owed but not recorded must keep the key: %v", err)
	}
}
