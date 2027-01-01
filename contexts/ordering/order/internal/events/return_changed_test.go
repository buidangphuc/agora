package events_test

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestBuildReturnChangedOutboxRow(t *testing.T) {
	at := time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)
	ret := store.OrderReturn{
		ID: "ret-1", OrderID: "ord-1", BuyerID: "b", SellerID: "s", Status: store.ReturnStatusRefundDecided,
		Kind: orderv1.ReturnKind_RETURN_KIND_GOODS, ReasonCode: orderv1.ReturnReason_RETURN_REASON_DEFECTIVE,
		Reason: "typed text", RefundAmount: 500, GoodsAmount: 400, ShippingAmount: 100, StatusChangedAt: at,
	}

	row, err := events.BuildReturnChangedOutboxRow(store.ReturnChange{
		Return: ret, Previous: store.ReturnStatusApproved, Order: store.Order{ID: "ord-1", BuyerID: "b", SellerID: "s"},
		By: store.By{Role: orderv1.UndoActor_UNDO_ACTOR_STAFF, ID: "s"},
	})
	require.NoError(t, err)
	assert.Equal(t, "return-changed:ret-1:refund_decided", row.EventID)
	assert.Equal(t, "ord-1", row.AggregateID)
	assert.Equal(t, "platform.order.v1.ReturnChanged", row.EventType)
	var env eventsv1.EventEnvelope
	require.NoError(t, proto.Unmarshal(row.Payload, &env))
	assert.Equal(t, row.EventID, env.GetEventId())
	assert.Equal(t, row.EventType, env.GetType())
	var got orderv1.ReturnChanged
	require.NoError(t, proto.Unmarshal(env.GetPayload(), &got))
	want := &orderv1.ReturnChanged{
		ReturnId: "ret-1", OrderId: "ord-1", BuyerId: "b", SellerId: "s",
		Status:         orderv1.ReturnStatus_RETURN_STATUS_REFUND_DECIDED,
		PreviousStatus: orderv1.ReturnStatus_RETURN_STATUS_APPROVED,
		Kind:           orderv1.ReturnKind_RETURN_KIND_GOODS, Actor: orderv1.UndoActor_UNDO_ACTOR_STAFF,
		ReasonCode: orderv1.ReturnReason_RETURN_REASON_DEFECTIVE, RefundAmount: 500, GoodsAmount: 400, ShippingAmount: 100,
		ChangedAt: env.GetOccurredAt(), ActorIsSeller: true,
		PreviousStage: orderv1.UndoStage_UNDO_STAGE_REFUND_SCHEDULED,
	}
	assert.True(t, proto.Equal(want, &got), "got %v", &got)
	assert.Equal(t, at, env.GetOccurredAt().AsTime())
}

func claimedLines() []store.ClaimLine {
	return []store.ClaimLine{{ItemID: "item-1", Quantity: 1}, {ItemID: "item-2", Quantity: 1}}
}

func TestTheClaimsMatchTheGoldenFiles(t *testing.T) {
	paidAt := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	order := func(id string, paid bool) store.Order {
		o := goldenOrder()
		o.ID = id
		o.Items[0].ID, o.Items[1].ID = "item-1", "item-2"
		o.Items[0].UnitPrice, o.Items[1].Quantity, o.Items[1].UnitPrice = 90000, 3, 30000
		if paid {
			o.PaidAt = &paidAt
		}
		o.FillPaid()
		if err := o.SpreadGoods(); err != nil {
			t.Fatal(err)
		}
		return o
	}
	claim := func(o store.Order, id string, reason orderv1.ReturnReason, status store.ReturnStatus) store.OrderReturn {
		c := store.OrderReturn{
			ID: id, OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Status: status, StatusChangedAt: paidAt,
			Kind: orderv1.ReturnKind_RETURN_KIND_GOODS, ReasonCode: reason, Lines: claimedLines(),
		}
		planned, err := store.PlanClaim(
			store.UndoInput{Order: func() store.Order { d := o; d.Status, d.DeliveredAt = store.OrderStatusShipped, &paidAt; return d }()},
			store.ClaimAsk{Kind: c.Kind, Reason: reason, Lines: c.Lines}, paidAt)
		if err != nil {
			t.Fatal(err)
		}
		c.RefundAmount, c.GoodsAmount, c.ShippingAmount = planned.RefundAmount, planned.GoodsAmount, planned.ShippingAmount
		return c
	}

	for name, status := range map[string]store.ReturnStatus{
		"return_changed_pending": store.ReturnStatusPending, "return_changed_approved": store.ReturnStatusApproved,
	} {
		t.Run(name, func(t *testing.T) {
			o := order("order-3", true)
			c := claim(o, "return-1", orderv1.ReturnReason_RETURN_REASON_DEFECTIVE, status)
			change := store.ReturnChange{Return: c, Order: o, By: store.By{Role: orderv1.UndoActor_UNDO_ACTOR_BUYER, ID: o.BuyerID}}
			if status == store.ReturnStatusApproved {
				change.Previous, change.By = store.ReturnStatusPending, store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER, ID: o.SellerID}
				change.Refund = &store.Undo{Money: c.RefundAmount}
			}
			row, err := events.BuildReturnChangedOutboxRow(change)
			require.NoError(t, err)
			testkit.MatchGoldenEvent(t, "testdata/"+name+".golden.json", row.Payload, &eventsv1.EventEnvelope{}, &orderv1.ReturnChanged{})
		})
	}

	for name, c := range map[string]struct {
		order, id string
		paid      bool
		reason    orderv1.ReturnReason
	}{
		"undo_decided_return_provider": {"order-3", "return-1", true, orderv1.ReturnReason_RETURN_REASON_DEFECTIVE},
		"undo_decided_return_cash":     {"order-4", "return-2", false, orderv1.ReturnReason_RETURN_REASON_WRONG_ITEM},
	} {
		t.Run(name, func(t *testing.T) {
			o := order(c.order, c.paid)
			ret := claim(o, c.id, c.reason, store.ReturnStatusApproved)
			in := store.UndoInput{Order: o, Claims: []store.OrderReturn{ret}}
			award := store.FullAward(in, ret, orderv1.UndoActor_UNDO_ACTOR_SELLER)
			d, err := store.PlanDecision(in, store.UndoAsk{Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Return: &ret, Award: &award})
			require.NoError(t, err)
			d.Undo.Seq, d.Undo.DecidedAt = 1, paidAt.Add(72*time.Hour)
			row, _, err := events.BuildUndoDecidedOutboxRow(d)
			require.NoError(t, err)
			testkit.MatchGoldenEvent(t, "testdata/"+name+".golden.json", row.Payload, &eventsv1.EventEnvelope{}, &orderv1.UndoDecided{})
		})
	}
}

func (r *rig) returnEvents(orderID string) map[orderv1.ReturnStatus]*orderv1.ReturnChanged {
	r.t.Helper()
	rows, err := r.pool.Query(r.t.Context(), `SELECT payload FROM order_outbox_events WHERE aggregate_id = $1 AND event_type = $2`,
		orderID, events.ReturnChangedEventType)
	require.NoError(r.t, err)
	payloads, err := pgx.CollectRows(rows, pgx.RowTo[[]byte])
	require.NoError(r.t, err)
	out := map[orderv1.ReturnStatus]*orderv1.ReturnChanged{}
	for _, payload := range payloads {
		var env eventsv1.EventEnvelope
		require.NoError(r.t, proto.Unmarshal(payload, &env))
		event := &orderv1.ReturnChanged{}
		require.NoError(r.t, proto.Unmarshal(env.GetPayload(), event))
		out[event.GetStatus()] = event
	}
	return out
}

func TestAClosedClaimNamesItsLines(t *testing.T) {
	r := newRig(t)
	r.orders = store.NewPostgresOrderRepository(r.pool, r.ob,
		store.WithCancelledOutbox(events.BuildCancelledOutboxRow),
		store.WithUndoOutbox(events.BuildUndoDecidedOutboxRow),
		store.WithClosedClaimOutbox(events.BuildReturnChangedOutboxRow))
	r.returns = store.NewPostgresReturnRepository(r.pool, r.ob, store.WithReturnChangedOutbox(events.BuildReturnChangedOutboxRow))

	o := r.createOrder(store.Order{TotalAmount: 30000, Items: []store.OrderItem{{ListingID: "lst_1", VariantID: "v1", Quantity: 3, UnitPrice: 10000}}})
	r.pay(o.ID)
	r.move(o.ID, store.OrderStatusPaid, store.OrderStatusShipped, parcelCode+o.ID)
	marked, err := r.orders.MarkDelivered(t.Context(), o.ID, parcelCode+o.ID, time.Now())
	require.NoError(t, err)
	require.True(t, marked)
	o = r.order(o.ID)
	claim, err := r.returns.CreateReturnCapped(t.Context(), store.OrderReturn{
		OrderID: o.ID, BuyerID: o.BuyerID, SellerID: o.SellerID, Status: store.ReturnStatusPending,
		Kind: orderv1.ReturnKind_RETURN_KIND_GOODS, ReasonCode: orderv1.ReturnReason_RETURN_REASON_DEFECTIVE,
		Lines: []store.ClaimLine{{ItemID: o.Items[0].ID, Quantity: 2}}, RequestKey: "k1",
	}, time.Now())
	require.NoError(t, err)
	_, err = r.returns.TransitionReturn(t.Context(), claim.ID, store.ReturnStatusPending, store.ReturnStatusApproved,
		store.By{Role: orderv1.UndoActor_UNDO_ACTOR_SELLER, ID: o.SellerID})
	require.NoError(t, err)
	_, err = r.pool.Exec(t.Context(), `UPDATE orders SET delivered_at = NULL WHERE id = $1`, o.ID)
	require.NoError(t, err)
	r.move(o.ID, store.OrderStatusShipped, store.OrderStatusCancelled, "",
		store.WithCancelReason(int32(orderv1.CancelReason_CANCEL_REASON_PARCEL_RETURNED)), store.WithParcelCode(parcelCode+o.ID))

	want := &orderv1.ReturnLineFact{OrderItemId: o.Items[0].ID, ListingId: "lst_1", VariantId: "v1", Quantity: 2}
	got := r.returnEvents(o.ID)
	for _, status := range []orderv1.ReturnStatus{
		orderv1.ReturnStatus_RETURN_STATUS_PENDING, orderv1.ReturnStatus_RETURN_STATUS_APPROVED, orderv1.ReturnStatus_RETURN_STATUS_CLOSED,
	} {
		lines := got[status].GetLines()
		if len(lines) != 1 || !proto.Equal(lines[0], want) {
			t.Errorf("%v lines = %v", status, lines)
		}
	}
	var undo eventsv1.EventEnvelope
	var payload []byte
	require.NoError(t, r.pool.QueryRow(t.Context(), `SELECT payload FROM order_outbox_events WHERE aggregate_id = $1 AND event_type = $2`,
		o.ID, events.UndoDecidedEventType).Scan(&payload))
	require.NoError(t, proto.Unmarshal(payload, &undo))
	var decided orderv1.UndoDecided
	require.NoError(t, proto.Unmarshal(undo.GetPayload(), &decided))
	if len(decided.GetLines()) != 0 {
		t.Errorf("the cancel has lines %v", decided.GetLines())
	}
}
