package reconcile_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/reconcile"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	job "github.com/buidangphuc/agora/packages/go/pkg/reconcile"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type listingFake struct {
	states map[string]*listingv1.ReservationState
	err    error
}

func (l *listingFake) BatchGetReservations(_ context.Context, req *listingv1.BatchGetReservationsRequest, _ ...grpc.CallOption) (*listingv1.BatchGetReservationsResponse, error) {
	if l.err != nil {
		return nil, l.err
	}
	resp := &listingv1.BatchGetReservationsResponse{}
	for _, id := range req.GetReservationIds() {
		if s, ok := l.states[id]; ok {
			resp.Reservations = append(resp.Reservations, s)
		}
	}
	return resp, nil
}

type stockRig struct {
	t       *testing.T
	pool    *pgxpool.Pool
	listing *listingFake
	now     time.Time
}

func newStockRig(t *testing.T) *stockRig {
	t.Helper()
	pool, err := pgxpool.New(t.Context(), testkit.MigratedDB(t).App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	return &stockRig{t: t, pool: pool, listing: &listingFake{states: map[string]*listingv1.ReservationState{}}, now: time.Now()}
}

func (r *stockRig) order(id string, status store.OrderStatus, updated time.Time, state listingv1.ReservationStatus, quantity int32, ours ...store.ReservationStatus) {
	r.t.Helper()
	res := "res-" + id
	if _, err := r.pool.Exec(r.t.Context(), `INSERT INTO orders (id, buyer_id, seller_id, status, total_amount, updated_at) VALUES ($1, 'b', 's', $2, 1, $3)`,
		id, int32(status), updated); err != nil {
		r.t.Fatal(err)
	}
	if _, err := r.pool.Exec(r.t.Context(), `INSERT INTO order_reservations (id, saga_id, order_id, listing_id, quantity, status, expires_at) VALUES ($1, 'saga', $2, 'L', 2, $3, now())`,
		res, id, int32(append(ours, store.ReservationStatusCommitted)[0])); err != nil {
		r.t.Fatal(err)
	}
	if state != listingv1.ReservationStatus_RESERVATION_STATUS_UNSPECIFIED {
		r.listing.states[res] = &listingv1.ReservationState{ReservationId: res, Status: state, Quantity: quantity}
	}
}

func (r *stockRig) check() job.Check {
	return reconcile.Stock(store.NewPostgresSagaRepository(r.pool), r.listing)
}

func (r *stockRig) want(open []job.Subject, want ...job.Subject) {
	r.t.Helper()
	found, err := r.check()(r.t.Context(), job.Period{From: r.now.Add(-time.Hour), To: r.now.Add(time.Hour)}, open)
	if err != nil {
		r.t.Fatal(err)
	}
	var got []job.Subject
	for _, d := range found {
		got = append(got, d.Subject)
		if d.Ours == "" || d.Theirs == "" {
			r.t.Errorf("%v names only one side: %q, %q", d.Subject, d.Ours, d.Theirs)
		}
	}
	slices.SortFunc(got, func(a, b job.Subject) int { return slices.Compare([]string{a.ID}, []string{b.ID}) })
	if !slices.Equal(got, want) {
		r.t.Fatalf("found %v, want %v", got, want)
	}
}

const (
	committed = listingv1.ReservationStatus_RESERVATION_STATUS_COMMITTED
	released  = listingv1.ReservationStatus_RESERVATION_STATUS_RELEASED
	unknown   = listingv1.ReservationStatus_RESERVATION_STATUS_UNSPECIFIED
)

func subject(rule, order string) job.Subject {
	return job.Subject{Rule: rule, ID: order + "/res-" + order}
}

func TestMatchingReservationsGiveNoItem(t *testing.T) {
	r := newStockRig(t)
	r.order("paid", store.OrderStatusPaid, r.now, committed, 2)
	r.order("gone", store.OrderStatusCancelled, r.now, released, 2)
	r.order("gone-unknown", store.OrderStatusCancelled, r.now, unknown, 0)
	r.want(nil)
}

func TestLostStockIsFound(t *testing.T) {
	r := newStockRig(t)
	r.order("gone", store.OrderStatusCancelled, r.now, committed, 2)
	r.want(nil, subject(reconcile.RuleCancelledOrderStock, "gone"))
}

func TestStockSoldTwiceIsFound(t *testing.T) {
	r := newStockRig(t)
	r.order("a", store.OrderStatusShipped, r.now, released, 2)
	r.order("b", store.OrderStatusShipped, r.now, unknown, 0)
	r.order("c", store.OrderStatusShipped, r.now, committed, 1)
	r.want(nil, subject(reconcile.RuleLiveOrderStock, "a"), subject(reconcile.RuleLiveOrderStock, "b"), subject(reconcile.RuleLiveOrderStock, "c"))
}

func TestAnOpenItemOutsideThePeriodIsLookedAtAgain(t *testing.T) {
	r := newStockRig(t)
	old := r.now.Add(-240 * time.Hour)
	r.order("wrong", store.OrderStatusCancelled, old, committed, 2)
	r.order("right", store.OrderStatusCancelled, old, released, 2)
	r.want(nil)
	open := []job.Subject{subject(reconcile.RuleCancelledOrderStock, "wrong"), subject(reconcile.RuleCancelledOrderStock, "right")}
	r.want(open, subject(reconcile.RuleCancelledOrderStock, "wrong"))
}

func TestAnUnreachableListingServiceFailsTheRun(t *testing.T) {
	r := newStockRig(t)
	r.order("gone", store.OrderStatusCancelled, r.now, committed, 2)
	r.listing.err = errors.New("listing is down")
	found, err := r.check()(t.Context(), job.Period{From: r.now.Add(-time.Hour), To: r.now.Add(time.Hour)}, nil)
	if !errors.Is(err, r.listing.err) || found != nil {
		t.Fatalf("check = %v, %v; want the error alone", found, err)
	}
}

func TestALostParcelGivesNoItem(t *testing.T) {
	r := newStockRig(t)
	r.order("lost", store.OrderStatusCancelled, r.now, committed, 2, store.ReservationStatusWrittenOff)
	r.want(nil)
}

func TestStockOfALostParcelGivenBackIsFound(t *testing.T) {
	r := newStockRig(t)
	r.order("lost", store.OrderStatusCancelled, r.now, released, 2, store.ReservationStatusWrittenOff)
	r.order("gone", store.OrderStatusCancelled, r.now, unknown, 0, store.ReservationStatusWrittenOff)
	r.want(nil, subject(reconcile.RuleLiveOrderStock, "gone"), subject(reconcile.RuleLiveOrderStock, "lost"))
}

func (r *stockRig) exec(sql string, args ...any) {
	r.t.Helper()
	if _, err := r.pool.Exec(r.t.Context(), sql, args...); err != nil {
		r.t.Fatal(err)
	}
}

func TestAnOrderThatHangsOnTheRoadIsFound(t *testing.T) {
	r := newStockRig(t)
	day := 24 * time.Hour
	handOver := func(id string, status store.OrderStatus, shipped, delivered *time.Time, updated time.Time) {
		r.exec(`INSERT INTO orders (id, buyer_id, seller_id, status, total_amount, tracking_number, shipped_at, delivered_at, updated_at)
			VALUES ($1, 'b', 's', $2, 1, $1, $3, $4, $5)`, id, int32(status), shipped, delivered, updated)
	}
	long, short := r.now.Add(-15*day), r.now.Add(-13*day)
	handOver("hangs", store.OrderStatusShipped, &long, nil, long)
	handOver("hangs-without-a-hand-over-time", store.OrderStatusShipped, nil, nil, long)
	handOver("on-the-way", store.OrderStatusShipped, &short, nil, long)
	handOver("delivered", store.OrderStatusShipped, &long, &short, long)
	handOver("ended", store.OrderStatusCancelled, &long, nil, long)
	item := func(id string) job.Subject { return job.Subject{Rule: reconcile.RuleUndeliveredOrder, ID: id} }

	r.want(nil, item("hangs"), item("hangs-without-a-hand-over-time"))

	open := []job.Subject{item("hangs"), item("hangs-without-a-hand-over-time")}
	r.exec(`UPDATE orders SET delivered_at = now() WHERE id = 'hangs'`)
	r.want(open, item("hangs-without-a-hand-over-time"))
	if !slices.Contains(reconcile.Rules, reconcile.RuleUndeliveredOrder) {
		t.Errorf("rules = %v, want the undelivered one, which the gauge is read by", reconcile.Rules)
	}
}
