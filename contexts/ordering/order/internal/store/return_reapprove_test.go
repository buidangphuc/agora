package store_test

import (
	"context"
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func rejectedReturn(ctx context.Context, t *testing.T, f returnFixture, o store.Order, amount int64) store.OrderReturn {
	t.Helper()
	r := newReturn(ctx, t, f, o, amount)
	if _, err := f.returns.TransitionReturn(ctx, r.ID, store.ReturnStatusPending, store.ReturnStatusRejected, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
		t.Fatal(err)
	}
	return r
}

func runRuleContract(t *testing.T, f returnFixture) {
	ctx := context.Background()
	const total = 1000000
	rule := func(id string) (bool, error) {
		_, won, err := f.returns.RuleReturn(ctx, buyerWins(f.returns, id), time.Now())
		return won, err
	}
	status := func(id string) store.ReturnStatus {
		t.Helper()
		got, err := f.returns.GetReturn(ctx, id)
		if err != nil {
			t.Fatal(err)
		}
		return got.Status
	}

	t.Run("TestRuleReturnFitsBoundary: Dispute refund: Rejected return that still fits is refunded", func(t *testing.T) {
		o := newReturnOrder(ctx, t, f, total)
		target := rejectedReturn(ctx, t, f, o, 400000)
		other := newReturn(ctx, t, f, o, 600000)
		got, won, err := f.returns.RuleReturn(ctx, buyerWins(f.returns, target.ID), time.Now())
		if err != nil || !won {
			t.Fatalf("want success at the exact boundary, got %v %v", won, err)
		}
		if got.Status != store.ReturnStatusRefundDecided || got.Undo == nil || got.Undo.Value != 400000 {
			t.Fatalf("returned row: %+v", got)
		}
		if status(other.ID) != store.ReturnStatusPending || f.rows(t, o.ID, target.ID) != 1 {
			t.Fatalf("other return %v, %d refund rows", status(other.ID), f.rows(t, o.ID, target.ID))
		}
		if won, err := rule(target.ID); won || err != nil {
			t.Fatalf("a second ruling = %v %v, want nothing", won, err)
		}
		if n := f.rows(t, o.ID, target.ID); n != 1 {
			t.Fatalf("%d refund rows", n)
		}
	})

	t.Run("TestRuleReturnIsCutToTheRemainder: Dispute refund: Rejected return that no longer fits gets the rest", func(t *testing.T) {
		o := newReturnOrder(ctx, t, f, total)
		target := rejectedReturn(ctx, t, f, o, 400000)
		other := newReturn(ctx, t, f, o, 700000)
		got, won, err := f.returns.RuleReturn(ctx, buyerWins(f.returns, target.ID), time.Now())
		if err != nil || !won || got.Undo == nil || got.Undo.Value != 300000 {
			t.Fatalf("got %+v %v %v", got.Undo, won, err)
		}
		if status(target.ID) != store.ReturnStatusRefundDecided {
			t.Fatalf("status = %v", status(target.ID))
		}
		if _, err := refundReturn(ctx, f.returns, mustApprove(ctx, t, f, other.ID)); err != nil {
			t.Fatal(err)
		}
	})

	t.Run("a ruling with nothing left stays rejected", func(t *testing.T) {
		o := newReturnOrder(ctx, t, f, total)
		target := rejectedReturn(ctx, t, f, o, 400000)
		newReturn(ctx, t, f, o, total)
		if _, err := rule(target.ID); !errors.Is(err, store.ErrRulingWaits) {
			t.Fatalf("want ErrRulingWaits, got %v", err)
		}
		if status(target.ID) != store.ReturnStatusRejected {
			t.Fatalf("must stay REJECTED, got %v", status(target.ID))
		}
	})

	t.Run("a rejected return does not reserve", func(t *testing.T) {
		o := newReturnOrder(ctx, t, f, total)
		target := rejectedReturn(ctx, t, f, o, 400000)
		rejectedReturn(ctx, t, f, o, 900000)
		if _, err := rule(target.ID); err != nil {
			t.Fatalf("other rejected returns must not count, got %v", err)
		}
	})

	t.Run("an unknown return", func(t *testing.T) {
		if _, err := rule("missing"); !errors.Is(err, store.ErrReturnNotFound) {
			t.Fatalf("want ErrReturnNotFound, got %v", err)
		}
	})

	t.Run("TestRuleReturnConcurrentSerialised: Dispute refund: Two rulings cannot pass the total", func(t *testing.T) {
		o := newReturnOrder(ctx, t, f, total)
		a := rejectedReturn(ctx, t, f, o, 400000)
		b := rejectedReturn(ctx, t, f, o, 400000)
		newReturn(ctx, t, f, o, 300000)
		var wg sync.WaitGroup
		var mu sync.Mutex
		var values []int64
		for _, id := range []string{a.ID, b.ID} {
			wg.Add(1)
			go func(id string) {
				defer wg.Done()
				got, _, err := f.returns.RuleReturn(ctx, buyerWins(f.returns, id), time.Now())
				mu.Lock()
				defer mu.Unlock()
				if err != nil || got.Undo == nil {
					t.Errorf("unexpected: %v", err)
					return
				}
				values = append(values, got.Undo.Value)
			}(id)
		}
		wg.Wait()
		slices.Sort(values)
		if !slices.Equal(values, []int64{300000, 400000}) {
			t.Fatalf("values = %v", values)
		}
	})
}

func mustApprove(ctx context.Context, t *testing.T, f returnFixture, id string) string {
	t.Helper()
	if _, err := f.returns.TransitionReturn(ctx, id, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER}); err != nil {
		t.Fatal(err)
	}
	return id
}

func TestRuleReturn_Postgres(t *testing.T) {
	pool := pgPool(t)
	ctx := context.Background()
	orders := store.NewPostgresOrderRepository(pool, newOutbox(t, pool))
	returns := store.NewPostgresReturnRepository(pool, newOutbox(t, pool), store.WithReturnUndoOutbox(fakeReturnOutbox))
	rows := func(t *testing.T, orderID, returnID string) int {
		var n int
		if err := pool.QueryRow(ctx, `SELECT count(*) FROM order_outbox_events WHERE aggregate_id = $1 AND event_id = $2`,
			orderID, "rr-"+returnID).Scan(&n); err != nil {
			t.Fatal(err)
		}
		return n
	}
	runRuleContract(t, returnFixture{orders: orders, returns: returns, rows: rows})
}
