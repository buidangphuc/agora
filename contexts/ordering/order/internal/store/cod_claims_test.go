package store_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

func fakeSettledOutbox(ret store.OrderReturn, currency string) (outbox.Row, error) {
	return outbox.Row{
		EventID: "so-" + ret.ID, AggregateType: "Order", AggregateID: ret.OrderID,
		EventType: "test.ReturnSettledOutside", Payload: []byte(ret.ID + "|" + currency),
	}, nil
}

func TestEveryMoveStampsTheTimeOfTheStatus(t *testing.T) {
	r := newEndingRig(t)
	ret := r.pending(r.order(false), 200000)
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
	ruled, _, err := r.returns.RuleReturn(t.Context(), ret.ID)
	if err != nil {
		t.Fatal(err)
	}
	later("the ruling", ruled)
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
			_, err := settleCash(t.Context(), r.returns, ret.ID)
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
	r.move(online.ID, store.ReturnStatusApproved, store.ReturnStatusRefundDecided)
	if n := countRows(t, r.pool, `SELECT count(*) FROM order_outbox_events WHERE event_id = $1`, "so-"+online.ID); n != 0 {
		t.Fatalf("a refund in the system wrote %d settled rows", n)
	}
}

func TestOpenCashIsAnObligationOfTheSeller(t *testing.T) {
	r := newErasureRig(t)
	r.addOrder("o-1", "u-1", "s-1", store.OrderStatusCompleted, 100000)
	r.addReturn("ret-1", "o-1", "u-1", "s-1", store.ReturnStatusRefundDecided)
	r.addCashUndo("ret-1", "o-1", "seller_says_paid")
	for state, seller := range map[string]int32{"seller_owes": 1, "seller_says_paid": 1, "seller_owes_ruled": 1, "cash_done": 0, "cash_closed": 0} {
		r.exec(`UPDATE order_undos SET money_state = $1`, state)
		for user, want := range map[string]int32{"s-1": seller, "u-1": 0} {
			got, err := r.repo.UserObligations(t.Context(), user)
			if err != nil {
				t.Fatal(err)
			}
			if got != (store.UserObligations{OpenReturns: want}) {
				t.Errorf("%s: %s has %+v, want only %d open returns", state, user, got, want)
			}
		}
	}
}
