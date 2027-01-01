package rpc_test

import (
	"bytes"
	"context"
	"log/slog"
	"strings"
	"testing"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func TestTheEventKnowsThePartyBehindARole(t *testing.T) {
	ctx := context.Background()
	pg := newPGOutbox(ctx, t)
	orders := pg.orders()
	returns := pg.returns(store.WithReturnUndoOutbox(events.BuildUndoDecidedOutboxRow),
		store.WithReturnChangedOutbox(events.BuildReturnChangedOutboxRow),
		store.WithUndoProgressedOutbox(events.BuildUndoProgressedOutboxRow))
	var logs bytes.Buffer
	env := rmaEnv{
		h: newHandler(t, newSvc(t, orders, nil, returns, nil, nil, nil, nil), nil,
			slog.New(slog.NewJSONHandler(&logs, nil)), withAudit(&fakeAudit{})),
		orders: orders, outbox: pg,
	}
	const staffID = "member-7f3a"
	member := func(id string) context.Context {
		return scopedUser(id, staffperm.ReturnDecide, "order.read", "order.write")
	}

	last := func(orderID, returnID string, want orderv1.ReturnStatus) *orderv1.ReturnChanged {
		t.Helper()
		var out *orderv1.ReturnChanged
		for _, row := range pg.EnqueuedRows(ctx) {
			if bytes.Contains(row.Payload, []byte(staffID)) {
				t.Fatalf("the id of the member is in %s", row.EventType)
			}
			var e eventsv1.EventEnvelope
			ev := &orderv1.ReturnChanged{}
			if row.EventType != events.ReturnChangedEventType || row.AggregateID != orderID {
				continue
			}
			if err := proto.Unmarshal(row.Payload, &e); err != nil {
				t.Fatal(err)
			}
			if err := proto.Unmarshal(e.GetPayload(), ev); err != nil {
				t.Fatal(err)
			}
			if ev.GetReturnId() == returnID && ev.GetStatus() == want {
				out = ev
			}
		}
		if out == nil {
			t.Fatalf("no ReturnChanged %v", want)
		}
		return out
	}
	approved := func(seller string) (string, string) {
		t.Helper()
		o := env.order(ctx, t, false)
		if seller != o.SellerID {
			if _, err := pg.pool.Exec(ctx, `UPDATE orders SET seller_id = $2 WHERE id = $1`, o.ID, seller); err != nil {
				t.Fatal(err)
			}
		}
		id := env.createReturn(ctx, t, o.ID, 100000)
		return o.ID, id
	}
	run := func(c context.Context, seller string, parties [2]bool) {
		t.Helper()
		orderID, id := approved(seller)
		for _, d := range []orderv1.ReturnDecision{approve, refundNow} {
			if err := env.decide(c, id, d); err != nil {
				t.Fatalf("%v: %v", d, err)
			}
		}
		ev := last(orderID, id, orderv1.ReturnStatus_RETURN_STATUS_REFUND_DECIDED)
		if ev.GetActorIsBuyer() != parties[0] || ev.GetActorIsSeller() != parties[1] {
			t.Fatalf("event = %v, want buyer %v seller %v", ev, parties[0], parties[1])
		}
	}
	run(rmaSeller(), "seller_1", [2]bool{false, true})
	run(member("member-who-sells"), "member-who-sells", [2]bool{false, true})
	run(member(staffID), "seller_1", [2]bool{false, false})

	orderID, id := approved("seller_1")
	if _, err := returns.TransitionReturn(ctx, id, store.ReturnStatusPending, store.ReturnStatusApproved, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SYSTEM}); err != nil {
		t.Fatal(err)
	}
	if ev := last(orderID, id, orderv1.ReturnStatus_RETURN_STATUS_APPROVED); ev.GetActorIsBuyer() || ev.GetActorIsSeller() {
		t.Fatalf("the timer is %v", ev)
	}
	if err := env.decide(rmaSeller(), id, refundNow); err != nil {
		t.Fatal(err)
	}
	if err := env.confirm(buyerCtxForRMA(), id); err != nil {
		t.Fatal(err)
	}
	var progressed []*orderv1.UndoProgressed
	for _, row := range pg.EnqueuedRows(ctx) {
		if row.EventType != events.UndoProgressedEventType || row.AggregateID != orderID {
			continue
		}
		var e eventsv1.EventEnvelope
		ev := &orderv1.UndoProgressed{}
		if err := proto.Unmarshal(row.Payload, &e); err != nil {
			t.Fatal(err)
		}
		if err := proto.Unmarshal(e.GetPayload(), ev); err != nil {
			t.Fatal(err)
		}
		progressed = append(progressed, ev)
	}
	if len(progressed) != 1 || !progressed[0].GetActorIsBuyer() || progressed[0].GetActorIsSeller() {
		t.Fatalf("progressed = %v", progressed)
	}
	if strings.Contains(logs.String(), staffID) {
		t.Fatalf("the id of the member is logged: %s", logs.String())
	}
}
