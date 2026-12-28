package store_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
)

const (
	refundDelay = 72 * time.Hour
	endingTotal = int64(500000)
)

type endingRig struct {
	t       *testing.T
	pool    *pgxpool.Pool
	orders  *store.PostgresOrderRepository
	returns *store.PostgresReturnRepository
}

func newEndingRig(t *testing.T) *endingRig {
	t.Helper()
	return newEndingRigOn(t, pgPool(t))
}

func newEndingRigOn(t *testing.T, pool *pgxpool.Pool) *endingRig {
	t.Helper()
	ob := newOutbox(t, pool)
	return &endingRig{
		t: t, pool: pool,
		orders: store.NewPostgresOrderRepository(pool, ob),
		returns: store.NewPostgresReturnRepository(pool, ob,
			store.WithReturnOutbox(fakeReturnOutbox), store.WithReturnAutoRefundAfter(refundDelay)),
	}
}

func (r *endingRig) order(paid bool) store.Order {
	r.t.Helper()
	o, err := r.orders.CreateOrder(r.t.Context(), store.Order{
		BuyerID: uid("b"), SellerID: uid("s"), TotalAmount: endingTotal, Currency: "VND",
		Items: []store.OrderItem{{ListingID: "l", Quantity: 1, UnitPrice: endingTotal}},
	})
	if err != nil {
		r.t.Fatal(err)
	}
	if paid {
		if o, err = r.orders.UpdateOrderStatusFrom(r.t.Context(), o.ID, store.OrderStatusPaid, fromPending, ""); err != nil {
			r.t.Fatal(err)
		}
	}
	return o
}

func (r *endingRig) pending(o store.Order, amount int64) store.OrderReturn {
	r.t.Helper()
	ret, err := requestOnShipped(r.t.Context(), r.pool, r.returns, store.OrderReturn{
		OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "broken", RefundAmount: amount,
	}, o.TotalAmount)
	if err != nil {
		r.t.Fatal(err)
	}
	return ret
}

func (r *endingRig) move(id string, from, to store.ReturnStatus) store.OrderReturn {
	r.t.Helper()
	ret, err := r.returns.TransitionReturn(r.t.Context(), id, from, to)
	if err != nil {
		r.t.Fatalf("%v -> %v: %v", from, to, err)
	}
	stored, err := r.returns.GetReturn(r.t.Context(), id)
	if err != nil {
		r.t.Fatal(err)
	}
	if (ret.AutoRefundAt == nil) != (stored.AutoRefundAt == nil) {
		r.t.Fatalf("%v -> %v: returned deadline %v, stored %v", from, to, ret.AutoRefundAt, stored.AutoRefundAt)
	}
	return stored
}

func (r *endingRig) wantDeadline(ret store.OrderReturn) {
	r.t.Helper()
	if ret.AutoRefundAt == nil || !ret.AutoRefundAt.Equal(ret.UpdatedAt.Add(refundDelay)) {
		r.t.Fatalf("auto_refund_at = %v, want %v", ret.AutoRefundAt, ret.UpdatedAt.Add(refundDelay))
	}
}

func (r *endingRig) refundRows(returnID string) int {
	return countRows(r.t, r.pool, `SELECT count(*) FROM order_outbox_events WHERE event_id = $1`, "rr-"+returnID)
}

func TestApprovalStampsTheAutoRefundDeadline(t *testing.T) {
	const (
		pending  = store.ReturnStatusPending
		approved = store.ReturnStatusApproved
		rejected = store.ReturnStatusRejected
		refunded = store.ReturnStatusRefunded
	)
	r := newEndingRig(t)
	o := r.order(true)
	ret := r.pending(o, 200000)
	if ret.AutoRefundAt != nil {
		t.Fatalf("a PENDING return has a refund deadline: %v", ret.AutoRefundAt)
	}

	first := r.move(ret.ID, pending, approved)
	r.wantDeadline(first)
	if got := r.move(ret.ID, approved, rejected); got.AutoRefundAt != nil {
		t.Fatalf("a rejection kept the deadline %v", got.AutoRefundAt)
	}

	again, err := r.returns.ReapproveReturn(t.Context(), ret.ID, o.TotalAmount)
	if err != nil {
		t.Fatal(err)
	}
	r.wantDeadline(again)
	if !again.AutoRefundAt.After(*first.AutoRefundAt) {
		t.Fatalf("the second approval kept the first deadline: %v then %v", first.AutoRefundAt, again.AutoRefundAt)
	}
	if got := r.move(ret.ID, approved, refunded); got.AutoRefundAt != nil {
		t.Fatalf("a refund kept the deadline %v", got.AutoRefundAt)
	}
}

func TestApprovalOfACashReturnHasNoDeadline(t *testing.T) {
	r := newEndingRig(t)
	o := r.order(false)
	ret := r.pending(o, 200000)
	if got := r.move(ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved); got.AutoRefundAt != nil {
		t.Fatalf("auto_refund_at = %v for an order never paid online", got.AutoRefundAt)
	}
	r.move(ret.ID, store.ReturnStatusApproved, store.ReturnStatusRejected)
	again, err := r.returns.ReapproveReturn(t.Context(), ret.ID, o.TotalAmount)
	if err != nil {
		t.Fatal(err)
	}
	if again.Status != store.ReturnStatusApproved || again.AutoRefundAt != nil {
		t.Fatalf("re-approved cash return = %+v, want APPROVED without a deadline", again)
	}
}

func TestReturnEndingMatchesHowTheOrderWasPaid(t *testing.T) {
	for name, tc := range map[string]struct {
		paid    bool
		refused store.ReturnStatus
		allowed store.ReturnStatus
		facts   int
	}{
		"cash on delivery": {false, store.ReturnStatusRefunded, store.ReturnStatusSettledOutside, 0},
		"paid online":      {true, store.ReturnStatusSettledOutside, store.ReturnStatusRefunded, 1},
	} {
		t.Run(name, func(t *testing.T) {
			r := newEndingRig(t)
			ret := r.pending(r.order(tc.paid), 200000)
			before := r.move(ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved)

			_, err := r.returns.TransitionReturn(t.Context(), ret.ID, store.ReturnStatusApproved, tc.refused)
			if !errors.Is(err, store.ErrReturnEndingNotAllowed) {
				t.Fatalf("APPROVED -> %v = %v, want ErrReturnEndingNotAllowed", tc.refused, err)
			}
			after, err := r.returns.GetReturn(t.Context(), ret.ID)
			if err != nil {
				t.Fatal(err)
			}
			if after.Status != store.ReturnStatusApproved || !after.UpdatedAt.Equal(before.UpdatedAt) {
				t.Fatalf("a refused ending changed the return: %+v", after)
			}
			if n := r.refundRows(ret.ID); n != 0 {
				t.Fatalf("a refused ending wrote %d refund rows", n)
			}

			r.move(ret.ID, store.ReturnStatusApproved, tc.allowed)
			if n := r.refundRows(ret.ID); n != tc.facts {
				t.Fatalf("refund rows = %d, want %d", n, tc.facts)
			}
		})
	}
}

func TestListAutoRefundableSelectsDueOnlineApprovedReturns(t *testing.T) {
	r := newEndingRig(t)
	approve := func(ret store.OrderReturn) string {
		return r.move(ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved).ID
	}
	first := approve(r.pending(r.order(true), 100000))
	second := approve(r.pending(r.order(true), 100000))
	r.pending(r.order(true), 100000)
	refunded := approve(r.pending(r.order(true), 100000))
	r.move(refunded, store.ReturnStatusApproved, store.ReturnStatusRefunded)
	rejected := approve(r.pending(r.order(true), 100000))
	r.move(rejected, store.ReturnStatusApproved, store.ReturnStatusRejected)
	cash := approve(r.pending(r.order(false), 100000))
	mustExec(t, r.pool, `UPDATE order_returns SET auto_refund_at = now() WHERE id = $1`, cash)

	list := func(now time.Time, limit int) string {
		t.Helper()
		due, err := r.returns.ListAutoRefundable(context.Background(), now, limit)
		if err != nil {
			t.Fatal(err)
		}
		ids := make([]string, len(due))
		for i, d := range due {
			ids[i] = d.ID
		}
		return strings.Join(ids, ",")
	}
	late := time.Now().Add(refundDelay + time.Hour)
	if got := list(late, 100); got != first+","+second {
		t.Fatalf("due = %q, want %q", got, first+","+second)
	}
	if got := list(late, 1); got != first {
		t.Fatalf("limit 1 = %q, want the oldest deadline %q", got, first)
	}
	if got := list(time.Now(), 100); got != "" {
		t.Fatalf("due before the deadline = %q, want none", got)
	}
}

func TestLostEndingsNeedNoSecondConnection(t *testing.T) {
	r := newEndingRig(t)
	cfg := r.pool.Config()
	cfg.MaxConns = 3
	small, err := pgxpool.NewWithConfig(t.Context(), cfg)
	if err != nil {
		t.Fatal(err)
	}
	defer small.Close()
	returns := store.NewPostgresReturnRepository(small, newOutbox(t, small), store.WithReturnOutbox(fakeReturnOutbox))
	ret := r.pending(r.order(true), 200000)
	r.move(ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved)

	ctx, cancel := context.WithTimeout(t.Context(), 5*time.Second)
	defer cancel()
	errs := make(chan error, 12)
	for range cap(errs) {
		go func() {
			_, err := returns.TransitionReturn(ctx, ret.ID, store.ReturnStatusApproved, store.ReturnStatusRefunded)
			errs <- err
		}()
	}
	wins := 0
	for range cap(errs) {
		if err := <-errs; err == nil {
			wins++
		} else if !errors.Is(err, store.ErrReturnStatusConflict) {
			t.Errorf("loser error = %v, want ErrReturnStatusConflict", err)
		}
	}
	if n := r.refundRows(ret.ID); wins != 1 || n != 1 {
		t.Fatalf("wins = %d, refund rows = %d, want 1 and 1", wins, n)
	}
}
