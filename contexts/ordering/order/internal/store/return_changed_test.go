package store_test

import (
	"errors"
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
		_, _ = r.returns.TransitionReturn(t.Context(), first.ID, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SYSTEM})
	}
	for range 2 {
		_, _ = r.returns.RefundReturn(t.Context(), first.ID, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_STAFF})
	}
	for range 2 {
		_, _ = r.returns.TransitionReturn(t.Context(), second.ID, store.ReturnStatusPending, store.ReturnStatusRejected, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER})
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

func TestAnApprovalNamesTheExpectedParts(t *testing.T) {
	r := newToldRig(t)
	for _, by := range []store.By{bySeller, bySystem} {
		o := r.order(false)
		ret := r.requested(o, 82396)
		approved, err := r.returns.TransitionReturn(t.Context(), ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved, by)
		if err != nil {
			t.Fatal(err)
		}
		got := toldEvents[orderv1.ReturnChanged](r, o.ID)
		ev := got[len(got)-1]
		if ev.GetStage() != stScheduled || ev.GetMoney() != 75290 || ev.GetXu() != 7106 || approved.AutoRefundAt == nil ||
			!ev.GetDeadlineAt().AsTime().Equal(*approved.AutoRefundAt) || ev.GetActor() != by.Role {
			t.Fatalf("event = %v", ev)
		}
	}

	o := r.order(false)
	ret := r.requested(o, 82396)
	mustExec(t, r.pool, `UPDATE orders SET platform_discount_amount = -1 WHERE id = $1`, o.ID)
	_, err := r.returns.TransitionReturn(t.Context(), ret.ID, store.ReturnStatusPending, store.ReturnStatusApproved, bySeller)
	if !errors.Is(err, store.ErrUndoImpossible) {
		t.Fatalf("err = %v, want ErrUndoImpossible", err)
	}
	kept, err := r.returns.GetReturn(t.Context(), ret.ID)
	if err != nil || kept.Status != store.ReturnStatusPending || len(toldEvents[orderv1.ReturnChanged](r, o.ID)) != 1 {
		t.Fatalf("return = %+v, %v", kept, err)
	}
}

func (r *toldRig) requested(o store.Order, amount int64) store.OrderReturn {
	r.t.Helper()
	ret, err := requestOnShipped(r.t.Context(), r.pool, r.returns, store.OrderReturn{
		OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Reason: "broken", RefundAmount: amount,
	}, 0)
	if err != nil {
		r.t.Fatal(err)
	}
	return ret
}
