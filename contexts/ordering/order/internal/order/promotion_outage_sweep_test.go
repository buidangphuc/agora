package order_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
)

type outageRig struct {
	domain *upstreamtest.Domain
	sagas  *store.PostgresSagaRepository
	flash  *holdFake
	promo  *fulPromo
	svc    *order.OrderService
}

func newOutageRig(t *testing.T) *outageRig {
	t.Helper()
	pg := newPGOutbox(t.Context(), t)
	r := &outageRig{
		domain: upstreamtest.NewDomain(map[string]int32{"lst_1": 10}),
		sagas:  pg.sagas(), flash: &holdFake{}, promo: newFulPromo(),
	}
	r.svc = newSvc(t, pg.orders(), nil, nil, nil, r.domain, nil, nil,
		order.WithSagaRepository(r.sagas), order.WithOrderFlashSaleClient(r.flash), order.WithPromotionClient(r.promo),
		order.WithReservationTTL(testTTL), order.WithReleaseRetry(time.Second, 1, time.Millisecond))
	return r
}

func (r *outageRig) fail(err error) {
	r.promo.setErrors(nil, err)
	r.flash.releaseFn = func(*promotionv1.ReleaseFlashSaleStockRequest) error { return err }
}

func (r *outageRig) calls() int { return len(r.promo.releases()) + len(r.flash.releasedIDs()) }

func (r *outageRig) stale(t *testing.T, vouchers, flash []string) string {
	t.Helper()
	ctx := context.Background()
	sg, _, err := r.sagas.CreateSaga(ctx, store.Saga{BuyerID: "b1"})
	if err != nil {
		t.Fatal(err)
	}
	res, err := r.sagas.CreateReservation(ctx, store.Reservation{
		ID: "res-" + sg.ID, SagaID: sg.ID, BuyerID: "b1", ListingID: "lst_1", Quantity: 1,
		Status: store.ReservationStatusReserved, ExpiresAt: time.Now().Add(24 * time.Hour),
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := r.domain.ReserveStock(ctx, reserveReq(res)); err != nil {
		t.Fatal(err)
	}
	if len(vouchers) > 0 {
		if err := r.sagas.RecordVoucherHolds(ctx, sg.ID, vouchers); err != nil {
			t.Fatal(err)
		}
	}
	if len(flash) > 0 {
		if err := r.sagas.RecordFlashHolds(ctx, sg.ID, flash); err != nil {
			t.Fatal(err)
		}
	}
	return sg.ID
}

func (r *outageRig) sweep(t *testing.T) {
	t.Helper()
	if _, err := r.svc.SweepExpiredReservations(context.Background(), time.Now().Add(2*testTTL)); err != nil {
		t.Fatal(err)
	}
}

func (r *outageRig) statuses(t *testing.T, ids []string) map[store.SagaStatus]int {
	t.Helper()
	got := map[store.SagaStatus]int{}
	for _, id := range ids {
		sg, err := r.sagas.GetSaga(context.Background(), id)
		if err != nil {
			t.Fatal(err)
		}
		got[sg.Status]++
	}
	return got
}

func TestStaleSagaSweepCallsPromotionOnceWhileItIsDown(t *testing.T) {
	const holding = 8
	for name, holds := range map[string]func(i int) (vouchers, flash []string){
		"voucher holds": func(i int) ([]string, []string) { return []string{fmt.Sprintf("v%d", i), fmt.Sprintf("w%d", i)}, nil },
		"flash holds":   func(i int) ([]string, []string) { return nil, []string{fmt.Sprintf("f%d", i), fmt.Sprintf("g%d", i)} },
		"both": func(i int) ([]string, []string) {
			return []string{fmt.Sprintf("v%d", i)}, []string{fmt.Sprintf("f%d", i)}
		},
	} {
		t.Run(name, func(t *testing.T) {
			r := newOutageRig(t)
			r.fail(status.Error(codes.Unavailable, "promotion down"))
			var ids []string
			for i := range holding {
				v, f := holds(i)
				ids = append(ids, r.stale(t, v, f))
			}
			stockOnly := r.stale(t, nil, nil)

			r.sweep(t)

			if n := r.calls(); n != 1 {
				t.Fatalf("one tick made %d promotion calls while promotion is down, want 1", n)
			}
			if got := r.statuses(t, []string{stockOnly}); got[store.SagaStatusCompensated] != 1 {
				t.Fatalf("an attempt without promotion holds must be settled: %v", got)
			}
			if got := r.statuses(t, ids); got[store.SagaStatusPending] != holding {
				t.Fatalf("attempts that still hold = %v, want %d PENDING", got, holding)
			}
			if n := r.domain.Stock("lst_1"); n != 10 {
				t.Fatalf("stock = %d, want every unit back", n)
			}

			r.fail(nil)
			r.sweep(t)
			if got := r.statuses(t, ids); got[store.SagaStatusCompensated] != holding {
				t.Fatalf("after promotion came back: %v, want %d COMPENSATED", got, holding)
			}
		})
	}
}

func TestStaleSagaSweepGoesOnAfterARefusedRelease(t *testing.T) {
	r := newOutageRig(t)
	r.fail(status.Error(codes.Internal, "refused"))
	for i := range 3 {
		r.stale(t, nil, []string{fmt.Sprintf("f%d", i)})
	}
	r.sweep(t)
	if n := r.calls(); n != 3 {
		t.Fatalf("a refused release is no outage: %d calls, want 3", n)
	}
}
