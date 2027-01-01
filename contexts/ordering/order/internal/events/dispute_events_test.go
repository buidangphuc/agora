package events_test

import (
	"testing"
	"time"

	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheEventsOfADisputeMatchTheGoldenFiles(t *testing.T) {
	paidAt := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	completedAt := paidAt.Add(72 * time.Hour)
	windowEnds := completedAt.Add(7 * 24 * time.Hour)
	rejectedAt := completedAt.Add(24 * time.Hour)
	openedAt := rejectedAt.Add(48 * time.Hour)
	endedAt := openedAt.Add(96 * time.Hour)

	order := func(id string, method paymentv1.PaymentMethod) store.Order {
		o := goldenOrder()
		o.ID, o.PaymentMethod, o.Status = id, int32(method), store.OrderStatusCompleted
		o.CompletedAt, o.ReturnWindowEndsAt = &completedAt, &windowEnds
		o.Items[0].ID, o.Items[1].ID = "item-1", "item-2"
		o.Items[0].UnitPrice, o.Items[1].Quantity, o.Items[1].UnitPrice = 90000, 3, 30000
		if int32(method) != store.CodPaymentMethod {
			o.PaidAt = &paidAt
		}
		o.FillPaid()
		if err := o.SpreadGoods(); err != nil {
			t.Fatal(err)
		}
		return o
	}
	online := order("order-7", paymentv1.PaymentMethod_PAYMENT_METHOD_MOCK_MOMO)
	cod := order("order-8", paymentv1.PaymentMethod(store.CodPaymentMethod))

	claim := func(o store.Order, id string) store.OrderReturn {
		return store.OrderReturn{
			ID: id, OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Status: store.ReturnStatusRejected,
			Kind: orderv1.ReturnKind_RETURN_KIND_GOODS, ReasonCode: orderv1.ReturnReason_RETURN_REASON_DEFECTIVE,
			RejectReason: orderv1.ReturnRejectReason_RETURN_REJECT_REASON_GOODS_USED,
			RefundAmount: 120000, GoodsAmount: 120000, StatusChangedAt: rejectedAt,
			Lines: claimedLines(),
		}
	}

	by := func(role orderv1.UndoActor, id string) store.By { return store.By{Role: role, ID: id} }
	buyer := by(orderv1.UndoActor_UNDO_ACTOR_BUYER, "buyer-1")
	dispute := by(orderv1.UndoActor_UNDO_ACTOR_DISPUTE, "staff-1")

	changed := func(c store.ReturnChange) (outbox.Row, *orderv1.ReturnChanged) {
		t.Helper()
		row, err := events.BuildReturnChangedOutboxRow(c)
		if err != nil {
			t.Fatal(err)
		}
		got := &orderv1.ReturnChanged{}
		decodeEvent(t, row, got)
		return row, got
	}
	disputed := claim(online, "return-7")
	disputed.Disputed = true
	opened := store.ReturnChange{
		Return: disputed, Previous: store.ReturnStatusRejected, Order: online, By: buyer, DisputeID: "dispute-1", At: openedAt,
	}
	closed := store.ReturnChange{
		Return: claim(online, "return-7"), Previous: store.ReturnStatusRejected, Order: online, By: dispute,
		WasDisputed: true, DisputeID: "dispute-1", At: endedAt,
	}
	ids := map[string]bool{}
	for name, c := range map[string]store.ReturnChange{
		"return_changed_rejected": {
			Return: claim(online, "return-7"), Previous: store.ReturnStatusPending, Order: online,
			By: by(orderv1.UndoActor_UNDO_ACTOR_SELLER, "seller-1"),
		},
		"return_changed_dispute_opened": opened,
		"return_changed_dispute_closed": closed,
	} {
		row, got := changed(c)
		ids[row.EventID] = true
		if !c.At.IsZero() && !got.GetChangedAt().AsTime().Equal(c.At) {
			t.Errorf("%s: changed_at %v, want %v", name, got.GetChangedAt().AsTime(), c.At)
		}
		testkit.MatchGoldenEvent(t, "testdata/"+name+".golden.json", row.Payload, &eventsv1.EventEnvelope{}, &orderv1.ReturnChanged{})
	}
	if len(ids) != 3 {
		t.Errorf("event ids = %v, want three", ids)
	}

	released := online
	released.ReturnsClosedAt = &completedAt
	opened.Order = released
	if _, got := changed(opened); got.GetOrderMoneyHeld() {
		t.Error("a released order says that money is held")
	}

	cashUndo := func(state orderv1.UndoMoneyState, version int32) store.Undo {
		return store.Undo{
			ID: "return:return-8", OrderID: cod.ID, ReturnID: "return-8", Kind: orderv1.UndoKind_UNDO_KIND_RETURN,
			Channel: orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH, Value: 120000, Goods: 120000, Money: 120000,
			MoneyState: state, MoneyStateAt: openedAt.Add(-time.Hour), Version: version,
		}
	}
	inDispute := cashUndo(orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID, 2)
	inDispute.Disputed = true
	reportedLate := cashUndo(orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID, 3)
	reportedLate.MoneyStateAt = endedAt
	for name, c := range map[string]store.StageChange{
		"undo_progressed_dispute_opened": {
			Undo: inDispute, Order: cod, By: buyer, At: openedAt,
			Previous:           orderv1.UndoStage_UNDO_STAGE_SELLER_SAYS_PAID,
			PreviousMoneyState: orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID,
		},
		"undo_progressed_ruled": {
			Undo: cashUndo(orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED, 3), Order: cod, By: dispute, At: endedAt,
			Previous:           orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE,
			PreviousMoneyState: orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES,
		},
		"undo_progressed_dispute_closed": {
			Undo: cashUndo(orderv1.UndoMoneyState_UNDO_MONEY_STATE_CASH_DONE, 3), Order: cod, By: dispute, At: endedAt,
			Previous:           orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE,
			PreviousMoneyState: orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID,
		},
		"undo_progressed_dispute_rejected_reported": {
			Undo: reportedLate, Order: cod, By: dispute, At: endedAt,
			Previous:           orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE,
			PreviousMoneyState: orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID,
		},
	} {
		row, err := events.BuildUndoProgressedOutboxRow(c)
		if err != nil {
			t.Fatal(err)
		}
		testkit.MatchGoldenEvent(t, "testdata/"+name+".golden.json", row.Payload, &eventsv1.EventEnvelope{}, &orderv1.UndoProgressed{})
	}

	for name, o := range map[string]store.Order{"undo_decided_ruled_provider": online, "undo_decided_ruled_cash": cod} {
		ret := claim(o, "return-9-"+o.ID)
		in := store.UndoInput{Order: o, Claims: []store.OrderReturn{ret}}
		award := store.FullAward(in, ret, orderv1.UndoActor_UNDO_ACTOR_DISPUTE)
		d, err := store.PlanDecision(in, store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_DISPUTE, Return: &ret, Award: &award})
		if err != nil {
			t.Fatal(err)
		}
		d.Undo.Seq, d.Undo.DecidedAt, d.By = 1, endedAt, dispute
		row, _, err := events.BuildUndoDecidedOutboxRow(d)
		if err != nil {
			t.Fatal(err)
		}
		testkit.MatchGoldenEvent(t, "testdata/"+name+".golden.json", row.Payload, &eventsv1.EventEnvelope{}, &orderv1.UndoDecided{})
	}
}

func decodeEvent(t *testing.T, row outbox.Row, into proto.Message) {
	t.Helper()
	var env eventsv1.EventEnvelope
	if err := proto.Unmarshal(row.Payload, &env); err != nil {
		t.Fatal(err)
	}
	if err := proto.Unmarshal(env.GetPayload(), into); err != nil {
		t.Fatal(err)
	}
}
