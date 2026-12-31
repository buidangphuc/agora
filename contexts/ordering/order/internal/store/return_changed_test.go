package store_test

import (
	"slices"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func (r *endingRig) told(orderID string) []string {
	r.t.Helper()
	rows, err := r.pool.Query(r.t.Context(), `SELECT payload FROM order_outbox_events WHERE aggregate_id = $1 AND event_type IN ('platform.order.v1.ReturnChanged', 'platform.order.v1.UndoDecided') ORDER BY ctid`, orderID)
	if err != nil {
		r.t.Fatal(err)
	}
	defer rows.Close()
	var out []string
	for rows.Next() {
		var raw []byte
		var env eventsv1.EventEnvelope
		if err := rows.Scan(&raw); err != nil {
			r.t.Fatal(err)
		}
		if err := proto.Unmarshal(raw, &env); err != nil {
			r.t.Fatal(err)
		}
		if env.GetType() == events.UndoDecidedEventType {
			out = append(out, "decided")
			continue
		}
		ev := &orderv1.ReturnChanged{}
		if err := proto.Unmarshal(env.GetPayload(), ev); err != nil {
			r.t.Fatal(err)
		}
		out = append(out, ev.GetReturnId()+" "+ev.GetPreviousStatus().String()+" "+ev.GetStatus().String()+" "+ev.GetActor().String())
	}
	if err := rows.Err(); err != nil {
		r.t.Fatal(err)
	}
	return out
}

func TestAReturnTellsEachStatusOnce(t *testing.T) {
	r := newEndingRig(t)
	ob := newOutbox(t, r.pool)
	r.returns = store.NewPostgresReturnRepository(r.pool, ob,
		store.WithReturnChangedOutbox(events.BuildReturnChangedOutboxRow),
		store.WithReturnUndoOutbox(events.BuildUndoDecidedOutboxRow))
	const (
		none     = "RETURN_STATUS_UNSPECIFIED"
		pending  = "RETURN_STATUS_PENDING"
		approved = "RETURN_STATUS_APPROVED"
		rejected = "RETURN_STATUS_REJECTED"
		decided  = "RETURN_STATUS_REFUND_DECIDED"
	)
	o := r.order(true)
	first, second := r.pending(o, 1000), r.pending(o, 1000)
	for range 2 {
		_, _ = r.returns.TransitionReturn(t.Context(), first.ID, store.ReturnStatusPending, store.ReturnStatusApproved, orderv1.UndoActor_UNDO_ACTOR_SYSTEM)
	}
	for range 2 {
		_, _ = r.returns.RefundReturn(t.Context(), first.ID, orderv1.UndoActor_UNDO_ACTOR_STAFF)
	}
	for range 2 {
		_, _ = r.returns.TransitionReturn(t.Context(), second.ID, store.ReturnStatusPending, store.ReturnStatusRejected, orderv1.UndoActor_UNDO_ACTOR_SELLER)
	}

	want := []string{
		first.ID + " " + none + " " + pending + " UNDO_ACTOR_BUYER",
		second.ID + " " + none + " " + pending + " UNDO_ACTOR_BUYER",
		first.ID + " " + pending + " " + approved + " UNDO_ACTOR_SYSTEM",
		"decided",
		first.ID + " " + approved + " " + decided + " UNDO_ACTOR_STAFF",
		second.ID + " " + pending + " " + rejected + " UNDO_ACTOR_SELLER",
	}
	if got := r.told(o.ID); !slices.Equal(got, want) {
		t.Fatalf("events =\n%q\nwant\n%q", got, want)
	}
}
