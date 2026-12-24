package order_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
)

type staleSagaRig struct {
	domain *upstreamtest.Domain
	sagas  *faultySagas
	promo  *msPromo
	flash  *holdFake
	svc    *order.OrderService
}

func newStaleSagaRig(t *testing.T) *staleSagaRig {
	t.Helper()
	r := &staleSagaRig{
		domain: upstreamtest.NewDomain(map[string]int32{"lst_1": 10}),
		sagas:  newFaultySagas(), promo: newMsPromo(nil), flash: &holdFake{},
	}
	r.svc = newSvc(t, fake.NewInMemoryOrderRepository(), nil, nil, nil, r.domain, nil, nil,
		order.WithSagaRepository(r.sagas), order.WithPromotionClient(r.promo), order.WithOrderFlashSaleClient(r.flash),
		order.WithReservationTTL(testTTL), order.WithReleaseRetry(time.Second, 1, time.Millisecond))
	return r
}

func (r *staleSagaRig) start(t *testing.T, id string) store.Saga {
	t.Helper()
	sg, _, err := r.sagas.CreateSaga(context.Background(), store.Saga{ID: id, BuyerID: "buyer_1", IdempotencyKey: "key_" + id})
	if err != nil {
		t.Fatal(err)
	}
	return sg
}

func (r *staleSagaRig) hold(t *testing.T, sagaID, id, orderID string, status store.ReservationStatus) {
	t.Helper()
	res := store.Reservation{
		ID: id, SagaID: sagaID, OrderID: orderID, ListingID: "lst_1", Quantity: 1,
		Status: status, ExpiresAt: time.Now().Add(time.Hour),
	}
	if _, err := r.domain.ReserveStock(context.Background(), reserveReq(res)); err != nil {
		t.Fatal(err)
	}
	if _, err := r.sagas.CreateReservation(context.Background(), res); err != nil {
		t.Fatal(err)
	}
}

func (r *staleSagaRig) sweep(t *testing.T, now time.Time) {
	t.Helper()
	if _, err := r.svc.SweepExpiredReservations(context.Background(), now); err != nil {
		t.Fatal(err)
	}
}

func (r *staleSagaRig) requireSaga(t *testing.T, id string, want store.SagaStatus, key string) {
	t.Helper()
	got, err := r.sagas.GetSaga(context.Background(), id)
	if err != nil || got.Status != want || got.IdempotencyKey != key {
		t.Errorf("saga %s = status %d, key %q (%v); want %d and %q", id, got.Status, got.IdempotencyKey, err, want, key)
	}
}

func TestStaleSagaWithAPlacedOrderIsCompletedNotCompensated(t *testing.T) {
	ctx := context.Background()
	r := newStaleSagaRig(t)
	r.start(t, "sg")
	r.hold(t, "sg", "bound", "ord_1", store.ReservationStatusCommitted)
	r.hold(t, "sg", "unbound", "", store.ReservationStatusReserved)
	if err := r.sagas.RecordVoucherHolds(ctx, "sg", []string{"shop:sg:s1"}); err != nil {
		t.Fatal(err)
	}
	if err := r.sagas.RecordFlashHolds(ctx, "sg", []string{"ord_1:lst_1:"}); err != nil {
		t.Fatal(err)
	}

	r.sweep(t, time.Now().Add(2*testTTL))

	r.requireSaga(t, "sg", store.SagaStatusCompleted, "key_sg")
	if r.domain.Calls.Release != 0 || r.domain.Stock("lst_1") != 8 {
		t.Errorf("stock releases %d, stock %d; want 0 and 8", r.domain.Calls.Release, r.domain.Stock("lst_1"))
	}
	if v, f := r.promo.released, r.flash.releasedIDs(); len(v)+len(f) != 0 {
		t.Errorf("released vouchers %v and flash holds %v of a placed order", v, f)
	}
}

func TestStaleSagaThatCannotBeSettledDoesNotBlockTheOthers(t *testing.T) {
	for name, fail := range map[string]func(*faultySagas){
		"reservations unreadable": func(s *faultySagas) { s.listBySaga["bad"] = errStoreDown },
		"status not written":      func(s *faultySagas) { s.finish["bad"] = errStoreDown },
	} {
		t.Run(name, func(t *testing.T) {
			r := newStaleSagaRig(t)
			for _, id := range []string{"ok_1", "bad", "ok_2"} {
				r.start(t, id)
				r.hold(t, id, "res_"+id, "", store.ReservationStatusReserved)
			}
			fail(r.sagas)

			r.sweep(t, time.Now().Add(2*testTTL))

			r.requireSaga(t, "bad", store.SagaStatusPending, "key_bad")
			for _, id := range []string{"ok_1", "ok_2"} {
				r.requireSaga(t, id, store.SagaStatusCompensated, "")
				if got := r.domain.State("res_" + id); got != upstreamtest.StateReleased {
					t.Errorf("stock of saga %s is %s, want released", id, got)
				}
			}
		})
	}
}

func TestPendingSagaIsLeftAloneUntilItsTTLHasPassed(t *testing.T) {
	r := newStaleSagaRig(t)
	sg := r.start(t, "sg")
	r.hold(t, "sg", "res", "", store.ReservationStatusReserved)

	r.sweep(t, sg.CreatedAt.Add(testTTL-time.Second))
	r.requireSaga(t, "sg", store.SagaStatusPending, "key_sg")
	if r.domain.Calls.Release != 0 {
		t.Errorf("release calls = %d before the TTL, want 0", r.domain.Calls.Release)
	}

	r.sweep(t, sg.CreatedAt.Add(testTTL))
	r.requireSaga(t, "sg", store.SagaStatusCompensated, "")
}
