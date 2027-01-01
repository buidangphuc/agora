package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestARejectionThatCannotBeDisputedNamesNoDate(t *testing.T) {
	e := newUndoViewRig(t)
	e.returns = e.outbox.returns(store.WithReturnUndoOutbox(events.BuildUndoDecidedOutboxRow),
		store.WithReturnChangedOutbox(events.BuildReturnChangedOutboxRow))
	e.h = newHandler(t, newSvc(t, e.orders, nil, e.returns, nil, nil, nil), nil, nil, withAudit(e.audit))

	told := func(returnID string) *orderv1.ReturnChanged {
		t.Helper()
		var payload []byte
		if err := e.outbox.pool.QueryRow(context.Background(), `SELECT payload FROM order_outbox_events WHERE event_id = $1`,
			events.ReturnChangedEventID(returnID, orderv1.ReturnStatus(store.ReturnStatusRejected))).Scan(&payload); err != nil {
			t.Fatal(err)
		}
		var envelope eventsv1.EventEnvelope
		var changed orderv1.ReturnChanged
		if err := proto.Unmarshal(payload, &envelope); err != nil {
			t.Fatal(err)
		}
		if err := proto.Unmarshal(envelope.GetPayload(), &changed); err != nil {
			t.Fatal(err)
		}
		return &changed
	}
	card := func(orderID, returnID string) *orderv1.OrderUndo {
		t.Helper()
		return rowOfReturn(t, e.list(buyerCtxForRMA(), t, orderID).GetUndos(), returnID)
	}

	free := e.deliveredLines(t, 0, 0, 0, 100000, 100000, store.OrderItem{ListingID: "l", Quantity: 1, UnitPrice: 100000})
	paidByVoucher := e.asked(t, viewClaim(free, "k", 0, 1)).ID
	e.decide(rmaSeller(), t, paidByVoucher, reject)
	if at := card(free.ID, paidByVoucher).GetDeadlineAt(); at != nil {
		t.Errorf("nothing left: card deadline %v", at.AsTime())
	}
	if at := told(paidByVoucher).GetDeadlineAt(); at != nil {
		t.Errorf("nothing left: event deadline %v", at.AsTime())
	}

	o, first := e.rejectedClaim(t)
	if card(o.ID, first).GetDeadlineAt() == nil || told(first).GetDeadlineAt() == nil {
		t.Error("a rejection that can be disputed names no date")
	}
	second := e.claim(t, o.ID, 82396)
	e.exec(t, `INSERT INTO order_dispute_holds (dispute_id, return_id, order_id, opened_at, asked_at, award_goods, award_shipping)
		VALUES ('d-all', $1, $2, now(), now(), 1000000, 0)`, first, o.ID)
	e.decide(rmaSeller(), t, second, reject)
	if at := card(o.ID, second).GetDeadlineAt(); at != nil {
		t.Errorf("held by another dispute: card deadline %v", at.AsTime())
	}
	if told(second).GetDeadlineAt() == nil {
		t.Error("held by another dispute: the event names no date")
	}
}
