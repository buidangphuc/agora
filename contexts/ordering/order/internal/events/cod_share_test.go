package events_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestTheCompletionNamesTheFullShare(t *testing.T) {
	completed := func(o store.Order) *orderv1.OrderCompleted {
		row, err := events.BuildCompletedOutboxRow(o)
		require.NoError(t, err)
		var env eventsv1.EventEnvelope
		var ev orderv1.OrderCompleted
		require.NoError(t, proto.Unmarshal(row.Payload, &env))
		require.NoError(t, proto.Unmarshal(env.GetPayload(), &ev))
		return &ev
	}
	shared := completed(store.Order{ID: "o-1", SellerID: "s", TotalAmount: 50000, XuAmount: 40000, PlatformDiscountAmount: 10000, DiscountAmount: 15000})
	assert.Equal(t, int64(40000), shared.GetXuAmount())
	assert.Equal(t, int64(10000), shared.GetPlatformDiscountAmount())
	assert.False(t, shared.GetPaidOnline())
	plain := completed(store.Order{ID: "o-2", SellerID: "s", TotalAmount: 50000, DiscountAmount: 5000})
	assert.Zero(t, plain.GetXuAmount()+plain.GetPlatformDiscountAmount())
}

func (e *dEnv) codOrderWithXu(id string) {
	e.t.Helper()
	if _, err := e.rig.orders.CreateOrder(context.Background(), store.Order{Items: oneLine(60000), ID: id, BuyerID: "buyer-1", SellerID: "seller-1", TotalAmount: 60000, XuAmount: 40000}); err != nil {
		e.t.Fatal(err)
	}
	if _, err := e.rig.orders.UpdateOrderStatusFrom(context.Background(), id, store.OrderStatusShipped, pendingOnly, "TRK-"+id); err != nil {
		e.t.Fatal(err)
	}
}

func TestARulingDecidesACodReturn(t *testing.T) {
	e := newDEnv(t)
	for name, from := range map[string]store.ReturnStatus{"rejected": store.ReturnStatusRejected, "approved": store.ReturnStatusApproved} {
		orderID, returnID := "o-"+name, "r-"+name
		e.codOrderWithXu(orderID)
		e.ret(returnID, orderID, 50000, from)
		for _, eventID := range []string{"evt-" + name, "evt-again-" + name} {
			ev := buyerFavour(eventID, returnID, orderID)
			ev.disputeID = "d-" + name
			mustOK(t, e.handle(ev))
		}
		got, err := e.returns.GetReturn(context.Background(), returnID)
		require.NoError(t, err)
		assert.Equal(t, store.ReturnStatusRefundDecided, got.Status, name)
		require.NotNil(t, got.Undo, name)
		assert.Equal(t, []int64{30000, 20000}, []int64{got.Undo.Money, got.Undo.Xu}, name)
		assert.True(t, got.Undo.XuOwed, name)
		assert.Equal(t, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES_RULED, got.Undo.MoneyState, name)
		var undone orderv1.UndoDecided
		e.rig.factOf(events.UndoDecidedEventID("return:"+returnID), &undone)
		assert.Equal(t, orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH, undone.GetChannel(), name)
		assert.Equal(t, int64(20000), undone.GetXu(), name)
		assert.Equal(t, orderID, undone.GetOrderId(), name)
		assert.Equal(t, "seller-1", undone.GetSellerId(), name)
		assert.Equal(t, 1, e.rig.outboxRowsOfType(orderID, events.UndoDecidedEventType), name)
	}
}
