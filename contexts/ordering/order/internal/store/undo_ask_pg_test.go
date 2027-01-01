package store_test

import (
	"bytes"
	"sync"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func newAskRig(t *testing.T) *undoRig {
	t.Helper()
	r := &undoRig{t: t, pool: pgPool(t)}
	ob := newOutbox(t, r.pool)
	r.orders = store.NewPostgresOrderRepository(r.pool, ob,
		store.WithUndoOutbox(events.BuildUndoDecidedOutboxRow), store.WithUndoRepeatOutbox(events.BuildUndoMoneyRepeatedOutboxRow))
	r.returns = store.NewPostgresReturnRepository(r.pool, ob, store.WithReturnUndoOutbox(events.BuildUndoDecidedOutboxRow))
	return r
}

func (r *undoRig) payloads(eventType string) [][]byte {
	r.t.Helper()
	rows, err := r.pool.Query(r.t.Context(), `SELECT payload FROM order_outbox_events WHERE event_type = $1 ORDER BY seq`, eventType)
	if err != nil {
		r.t.Fatal(err)
	}
	defer rows.Close()
	var out [][]byte
	for rows.Next() {
		var value []byte
		if err := rows.Scan(&value); err != nil {
			r.t.Fatal(err)
		}
		var env eventsv1.EventEnvelope
		if err := proto.Unmarshal(value, &env); err != nil {
			r.t.Fatal(err)
		}
		out = append(out, env.GetPayload())
	}
	return out
}

func TestTheQuestionHoldsTheFirstBody(t *testing.T) {
	r := newAskRig(t)
	o := r.order(true)
	r.decide(r.approved(o, 100000).ID)
	if _, err := r.returns.RefundGoodwill(t.Context(), o.ID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_STAFF},
		store.Goodwill{RefundID: uid("g"), Goods: 20000, Note: "late"}, time.Now()); err != nil {
		t.Fatal(err)
	}
	if _, err := r.orders.UpdateOrderStatusFrom(t.Context(), o.ID, store.OrderStatusCancelled,
		[]store.OrderStatus{store.OrderStatusPaid}, ""); err != nil {
		t.Fatal(err)
	}
	mustExec(t, r.pool, `UPDATE order_undos SET money_state = 'on_the_way' WHERE kind = 'goodwill'`)
	n, err := r.orders.AskUndosAgain(t.Context(), time.Now().Add(11*time.Minute), 100)
	if err != nil || n != 3 {
		t.Fatalf("asked %d, %v", n, err)
	}
	first := map[string][]byte{}
	for _, body := range r.payloads(events.UndoDecidedEventType) {
		var e orderv1.UndoDecided
		if err := proto.Unmarshal(body, &e); err != nil {
			t.Fatal(err)
		}
		first[e.GetUndoId()] = body
	}
	questions := r.payloads("platform.order.v1.UndoMoneyRepeated")
	if len(questions) != 3 {
		t.Fatalf("%d questions", len(questions))
	}
	for _, body := range questions {
		var q orderv1.UndoMoneyRepeated
		if err := proto.Unmarshal(body, &q); err != nil {
			t.Fatal(err)
		}
		got, err := proto.Marshal(q.GetUndo())
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(got, first[q.GetUndo().GetUndoId()]) || q.GetAsk() != 1 {
			t.Fatalf("question %v differs from the first event", &q)
		}
		want := orderv1.UndoMoneyState_UNDO_MONEY_STATE_TO_SEND
		if q.GetUndo().GetKind() == orderv1.UndoKind_UNDO_KIND_GOODWILL {
			want = orderv1.UndoMoneyState_UNDO_MONEY_STATE_ON_THE_WAY
		}
		if q.GetMoneyState() != want {
			t.Fatalf("money state = %v, want %v", q.GetMoneyState(), want)
		}
	}
}

func TestTwoReplicasAskOnce(t *testing.T) {
	r := newAskRig(t)
	for range 50 {
		r.cancelled(true)
	}
	var wg sync.WaitGroup
	at := time.Now().Add(11 * time.Minute)
	for range 2 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := r.orders.AskUndosAgain(t.Context(), at, 100); err != nil {
				t.Error(err)
			}
		}()
	}
	wg.Wait()
	if n := countRows(t, r.pool, `SELECT count(DISTINCT event_id) FROM order_outbox_events WHERE event_type = 'platform.order.v1.UndoMoneyRepeated'`); n != 50 {
		t.Fatalf("%d questions", n)
	}
}

func TestARunAsksAtMostItsBatch(t *testing.T) {
	r := newAskRig(t)
	for range 3 {
		r.cancelled(true)
	}
	at := time.Now().Add(11 * time.Minute)
	for _, want := range []int{2, 1, 0} {
		if n, err := r.orders.AskUndosAgain(t.Context(), at, 2); err != nil || n != want {
			t.Fatalf("asked %d, %v, want %d", n, err, want)
		}
	}
}
