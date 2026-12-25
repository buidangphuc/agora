package store_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func fakeSettledOutbox(ret store.OrderReturn, currency string) (outbox.Row, error) {
	return outbox.Row{
		EventID: "so-" + ret.ID, AggregateType: "Order", AggregateID: ret.OrderID,
		EventType: "test.ReturnSettledOutside", Payload: []byte(ret.ID + "|" + currency),
	}, nil
}

func TestEveryMoveStampsTheTimeOfTheStatus(t *testing.T) {
	r := newEndingRig(t)
	o := r.order(false)
	ret := r.pending(o, 200000)
	if ret.StatusChangedAt.IsZero() || !ret.StatusChangedAt.Equal(ret.CreatedAt) {
		t.Fatalf("a new return changed its status at %v, want its creation %v", ret.StatusChangedAt, ret.CreatedAt)
	}
	last := ret.StatusChangedAt
	later := func(step string, got store.OrderReturn) {
		t.Helper()
		if !got.StatusChangedAt.After(last) {
			t.Fatalf("%s left status_changed_at at %v", step, got.StatusChangedAt)
		}
		last = got.StatusChangedAt
	}
	later("the approval", r.move(ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved))
	later("the rejection", r.move(ret.ID, store.ReturnStatusApproved, store.ReturnStatusRejected))
	again, err := r.returns.ReapproveReturn(t.Context(), ret.ID, o.TotalAmount)
	if err != nil {
		t.Fatal(err)
	}
	later("the second approval", again)
	later("the settlement", r.move(ret.ID, store.ReturnStatusApproved, store.ReturnStatusSettledOutside))
}

func TestASettlementOutsideIsAnnouncedOnce(t *testing.T) {
	r := newEndingRig(t)
	r.returns = store.NewPostgresReturnRepository(r.pool, newOutbox(t, r.pool),
		store.WithReturnOutbox(fakeReturnOutbox), store.WithReturnSettledOutbox(fakeSettledOutbox))
	ret := r.pending(r.order(false), 200000)
	r.move(ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved)

	errs := make(chan error, 4)
	for range cap(errs) {
		go func() {
			_, err := r.returns.TransitionReturn(t.Context(), ret.ID, store.ReturnStatusApproved, store.ReturnStatusSettledOutside)
			errs <- err
		}()
	}
	wins := 0
	for range cap(errs) {
		if <-errs == nil {
			wins++
		}
	}
	rows := countRows(t, r.pool, `SELECT count(*) FROM order_outbox_events WHERE event_id = $1`, "so-"+ret.ID)
	if wins != 1 || rows != 1 || r.refundRows(ret.ID) != 0 {
		t.Fatalf("wins = %d, settled rows = %d, refund rows = %d, want 1, 1 and 0", wins, rows, r.refundRows(ret.ID))
	}

	online := r.pending(r.order(true), 200000)
	r.move(online.ID, store.ReturnStatusPending, store.ReturnStatusApproved)
	r.move(online.ID, store.ReturnStatusApproved, store.ReturnStatusRefunded)
	if n := countRows(t, r.pool, `SELECT count(*) FROM order_outbox_events WHERE event_id = $1`, "so-"+online.ID); n != 0 {
		t.Fatalf("a refund in the system wrote %d settled rows", n)
	}
}

func TestAFreshSettlementIsAnObligationOfTheSeller(t *testing.T) {
	r := newErasureRig(t)
	r.addOrder("o-1", "u-1", "s-1", store.OrderStatusCompleted, 1)
	r.addReturn("ret-1", "o-1", "u-1", "s-1", store.ReturnStatusSettledOutside)
	for days, seller := range map[int]int32{6: 1, 8: 0} {
		r.exec(`UPDATE order_returns SET status_changed_at = now() - make_interval(days => $1)`, days)
		for user, want := range map[string]int32{"s-1": seller, "u-1": 0} {
			got, err := r.repo.UserObligations(t.Context(), user)
			if err != nil {
				t.Fatal(err)
			}
			if got != (store.UserObligations{OpenReturns: want}) {
				t.Errorf("day %d: %s has %+v, want only %d open returns", days, user, got, want)
			}
		}
	}
}

func TestOldReturnsKeepTheTimeOfTheirLastUpdate(t *testing.T) {
	db := testkit.MigratedDB(t)
	r, owner := newEndingRigOn(t, openPool(t, db.App)), openPool(t, db.Owner)
	ret := r.pending(r.order(false), 200000)
	mustExec(t, owner, `ALTER TABLE order_returns DROP COLUMN status_changed_at`)
	mustExec(t, r.pool, `UPDATE order_returns SET updated_at = now() - interval '9 days'`)
	mustExec(t, owner, `DROP TABLE seller_cod_flags`)
	mustExec(t, owner, readMigration(t, "0005_cod_refund_claims.up.sql"))
	got, err := r.returns.GetReturn(t.Context(), ret.ID)
	if err != nil {
		t.Fatal(err)
	}
	if age := time.Since(got.StatusChangedAt); age < 8*24*time.Hour {
		t.Fatalf("status_changed_at is %v old, want that of updated_at", age)
	}
}
