package store_test

import (
	"errors"
	"slices"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

var (
	byBuyer  = store.By{Role: orderv1.UndoActor_UNDO_ACTOR_BUYER}
	bySystem = store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SYSTEM}
)

type toldRig struct {
	*undoRig
	mu   sync.Mutex
	fail bool
}

func newToldRig(t *testing.T) *toldRig {
	t.Helper()
	r := &toldRig{undoRig: &undoRig{t: t, pool: pgPool(t)}}
	ob := newOutbox(t, r.pool)
	progressed := func(c store.StageChange) (outbox.Row, error) {
		r.mu.Lock()
		defer r.mu.Unlock()
		if r.fail {
			return outbox.Row{}, errors.New("boom")
		}
		return events.BuildUndoProgressedOutboxRow(c)
	}
	r.orders = store.NewPostgresOrderRepository(r.pool, ob, store.WithUndoOutbox(events.BuildUndoDecidedOutboxRow),
		store.WithStageOutbox(progressed), store.WithClosedClaimOutbox(events.BuildReturnChangedOutboxRow),
		store.WithUndoRepeatOutbox(events.BuildUndoMoneyRepeatedOutboxRow))
	r.returns = store.NewPostgresReturnRepository(r.pool, ob, store.WithReturnUndoOutbox(events.BuildUndoDecidedOutboxRow),
		store.WithReturnChangedOutbox(events.BuildReturnChangedOutboxRow), store.WithUndoProgressedOutbox(progressed),
		store.WithReturnAutoRefundAfter(refundDelay))
	return r
}

func toldEvents[T any, P interface {
	*T
	proto.Message
}](r *toldRig, orderID string) []P {
	r.t.Helper()
	name := string(P(new(T)).ProtoReflect().Descriptor().FullName())
	rows, err := r.pool.Query(r.t.Context(), `SELECT payload FROM order_outbox_events WHERE aggregate_id = $1 AND event_type = $2 ORDER BY ctid`, orderID, name)
	if err != nil {
		r.t.Fatal(err)
	}
	defer rows.Close()
	var out []P
	for rows.Next() {
		var raw []byte
		var env eventsv1.EventEnvelope
		ev := P(new(T))
		if err := rows.Scan(&raw); err != nil {
			r.t.Fatal(err)
		}
		if err := proto.Unmarshal(raw, &env); err != nil {
			r.t.Fatal(err)
		}
		if err := proto.Unmarshal(env.GetPayload(), ev); err != nil {
			r.t.Fatal(err)
		}
		out = append(out, ev)
	}
	if err := rows.Err(); err != nil {
		r.t.Fatal(err)
	}
	return out
}

func (r *toldRig) progressed(orderID string) []*orderv1.UndoProgressed {
	return toldEvents[orderv1.UndoProgressed](r, orderID)
}

func (r *toldRig) cashUndo() (store.Order, store.Undo) {
	r.t.Helper()
	o := r.order(false)
	return o, r.decide(r.approved(o, 82396).ID)
}

func TestMoneyThatIsStuckTwiceIsToldTwice(t *testing.T) {
	r := newToldRig(t)
	o, id := r.cancelled(true)
	for i, state := range []paymentv1.UndoTransferState{
		onTheWay, paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_STUCK, onTheWay,
		paymentv1.UndoTransferState_UNDO_TRANSFER_STATE_STUCK, paidTransfer,
	} {
		a := store.UndoAnswer{UndoID: id, OrderID: o.ID, Version: int32(i + 1), Booking: bookedBooking, Transfer: state}
		r.answer(a, time.Now())
		r.answer(a, time.Now())
	}
	var versions []int32
	var stages []orderv1.UndoStage
	ids := map[string]bool{}
	for _, ev := range r.progressed(o.ID) {
		versions, stages = append(versions, ev.GetVersion()), append(stages, ev.GetStage())
		if ev.GetActor() != orderv1.UndoActor_UNDO_ACTOR_SYSTEM || ev.GetPreviousStage() == ev.GetStage() {
			t.Fatalf("event = %v", ev)
		}
	}
	rows, err := r.pool.Query(t.Context(), `SELECT event_id FROM order_outbox_events WHERE aggregate_id = $1 AND event_type = 'platform.order.v1.UndoProgressed'`, o.ID)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var eventID string
		if err := rows.Scan(&eventID); err != nil {
			t.Fatal(err)
		}
		ids[eventID] = true
	}
	want := []orderv1.UndoStage{stOnTheWay, stStuck, stOnTheWay, stStuck, stPaid}
	if !slices.Equal(versions, []int32{2, 3, 4, 5, 6}) || !slices.Equal(stages, want) || len(ids) != 5 || !ids["undo-progressed:"+id+":6"] {
		t.Fatalf("versions = %v stages = %v ids = %v", versions, stages, ids)
	}
}

func TestAnAnswerThatChangesNoStageIsSilent(t *testing.T) {
	r := newToldRig(t)
	o, id := r.cancelled(true)
	a := store.UndoAnswer{UndoID: id, OrderID: o.ID, Version: 1, Booking: bookedBooking, Transfer: onTheWay}
	r.answer(a, time.Now())
	for day := range 7 {
		a.Version, a.CommissionBack, a.SellerNet, a.CashDone = int32(day+2), int64(day), int64(-day), day%2 == 0
		r.answer(a, time.Now().Add(time.Duration(day)*24*time.Hour))
	}
	if got := r.progressed(o.ID); len(got) != 1 {
		t.Fatalf("events = %v", got)
	}
	if k := readKept(t, r.pool, id); k.Version != 8 || k.CommissionBack != 6 || k.SellerNet != -6 {
		t.Fatalf("kept = %+v", k)
	}
}

func TestAFailedEventLeavesTheAnswerUnapplied(t *testing.T) {
	r := newToldRig(t)
	o, id := r.cancelled(true)
	a := store.UndoAnswer{UndoID: id, OrderID: o.ID, Version: 1, Booking: bookedBooking, Transfer: onTheWay}
	r.fail = true
	if _, err := r.orders.ApplyUndoAnswer(t.Context(), a, time.Now()); err == nil {
		t.Fatal("the answer was applied without its event")
	}
	if k := readKept(t, r.pool, id); k.Version != 0 || k.Booking != "waiting" || k.Money != "to_send" {
		t.Fatalf("kept = %+v", k)
	}
	r.fail = false
	r.answer(a, time.Now())
	if k := readKept(t, r.pool, id); k.Version != 1 || k.Money != "on_the_way" || len(r.progressed(o.ID)) != 1 {
		t.Fatalf("kept = %+v", k)
	}
}

func TestAnAnswerAndTheCashAtOnce(t *testing.T) {
	r := newToldRig(t)
	for i := range 20 {
		o, u := r.cashUndo()
		var wg sync.WaitGroup
		errs := make(chan error, 2)
		wg.Add(2)
		go func() {
			defer wg.Done()
			_, err := r.orders.ApplyUndoAnswer(t.Context(), store.UndoAnswer{UndoID: u.ID, OrderID: o.ID, Version: 1, Booking: bookedBooking}, time.Now())
			errs <- err
		}()
		go func() {
			defer wg.Done()
			var err error
			if i%2 == 0 {
				_, err = r.returns.ReportCashPaid(t.Context(), u.ReturnID, bySeller)
			} else {
				_, err = r.returns.ConfirmCash(t.Context(), u.ReturnID, byBuyer)
			}
			errs <- err
		}()
		wg.Wait()
		for range 2 {
			if err := <-errs; err != nil {
				t.Fatal(err)
			}
		}
		got := r.progressed(o.ID)
		var version int32
		var money string
		if err := r.pool.QueryRow(t.Context(), `SELECT version, money_state FROM order_undos WHERE id = $1`, u.ID).Scan(&version, &money); err != nil {
			t.Fatal(err)
		}
		want := map[string]orderv1.UndoStage{"seller_says_paid": stSaysPaid, "cash_done": stDone}[money]
		if len(got) != 1 || version != 2 || got[0].GetVersion() != version || got[0].GetStage() != want {
			t.Fatalf("version %d money %s events %v", version, money, got)
		}
	}
}

func TestTheEventKnowsAnErasedParty(t *testing.T) {
	r := newToldRig(t)
	o, u := r.cashUndo()
	if err := r.orders.EraseUser(t.Context(), o.BuyerID); err != nil {
		t.Fatal(err)
	}
	mustExec(t, r.pool, `UPDATE order_undos SET money_state_at = now() - interval '20 days' WHERE id = $1`, u.ID)
	if _, err := r.returns.ReportCashPaid(t.Context(), u.ReturnID, bySeller); err != nil {
		t.Fatal(err)
	}
	if got := r.progressed(o.ID); len(got) != 1 || !got[0].GetBuyerErased() || got[0].GetSellerErased() {
		t.Fatalf("events = %v", got)
	}

	completed := r.order(false)
	mustExec(t, r.pool, `UPDATE orders SET status = 4, delivered_at = now() WHERE id = $1`, completed.ID)
	if err := r.orders.EraseUser(t.Context(), completed.SellerID); err != nil {
		t.Fatal(err)
	}
	if _, err := r.returns.CreateReturnCapped(t.Context(), store.OrderReturn{
		OrderID: completed.ID, BuyerID: completed.BuyerID, SellerID: completed.SellerID, Reason: "broken", RefundAmount: 1000,
	}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if got := toldEvents[orderv1.ReturnChanged](r, completed.ID); len(got) != 1 || !got[0].GetSellerErased() || got[0].GetBuyerErased() {
		t.Fatalf("events = %v", got)
	}

	other := r.order(false)
	ret := r.approved(other, 1000)
	r.decide(ret.ID)
	for _, ev := range toldEvents[orderv1.ReturnChanged](r, other.ID) {
		if ev.GetBuyerErased() || ev.GetSellerErased() {
			t.Fatalf("event of another order = %v", ev)
		}
	}
	for _, ev := range toldEvents[orderv1.UndoDecided](r, other.ID) {
		if ev.GetBuyerErased() || ev.GetSellerErased() {
			t.Fatalf("event of another order = %v", ev)
		}
	}
}
