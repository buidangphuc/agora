package events_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestUndoDecidedEnvelopeMatchesContract(t *testing.T) {
	at := time.Date(2026, 12, 31, 8, 0, 0, 0, time.UTC)
	o := store.Order{
		ID: "ord-1", BuyerID: "b", SellerID: "s", Currency: "VND", TotalAmount: 392000, XuAmount: 37000,
		GoodsPaid: 397000, ShippingPaid: 32000, PaidAt: &at, CancelReason: int32(orderv1.CancelReason_CANCEL_REASON_CHANGED_MIND),
		Items: []store.OrderItem{{ListingID: "l", Quantity: 1, UnitPrice: 447000}},
	}
	undo := store.Undo{
		ID: "return:r1", OrderID: "ord-1", ReturnID: "r1", Seq: 2, Kind: orderv1.UndoKind_UNDO_KIND_RETURN,
		Actor: orderv1.UndoActor_UNDO_ACTOR_SELLER, Channel: orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER, Before: 1, Value: 9, Goods: 5,
		Shipping: 4, Money: 6, Xu: 3, Voucher: 2, AllGoodsUndone: true, DecidedAt: at,
	}
	row, _, err := events.BuildUndoDecidedOutboxRow(store.DecidedUndo{
		Undo: undo, Order: o, GoodsUndone: 10, ShippingUndone: 11,
		VoucherUndone: 12, AskedValue: 13, ReturnReason: orderv1.ReturnReason_RETURN_REASON_DEFECTIVE,
	})
	require.NoError(t, err)

	var env eventsv1.EventEnvelope
	var got orderv1.UndoDecided
	require.NoError(t, proto.Unmarshal(row.Payload, &env))
	require.NoError(t, proto.Unmarshal(env.GetPayload(), &got))
	assert.Equal(t, "undo-decided:return:r1", row.EventID)
	assert.Equal(t, row.EventID, env.GetEventId())
	assert.Equal(t, string(got.ProtoReflect().Descriptor().FullName()), env.GetType())
	assert.Equal(t, env.GetType(), row.EventType)
	assert.Equal(t, "Order", row.AggregateType)
	assert.Equal(t, "ord-1", row.AggregateID)
	assert.Equal(t, []int64{1, 9, 5, 4, 6, 3, 2, 429000, 397000, 10, 11, 12, 13}, []int64{
		got.GetBeforeValue(), got.GetValue(), got.GetGoodsValue(),
		got.GetShippingValue(), got.GetMoney(), got.GetXu(), got.GetPlatformVoucher(), got.GetOrderValue(), got.GetGoodsPaid(),
		got.GetGoodsUndone(), got.GetShippingUndone(), got.GetPlatformVoucherUndone(), got.GetAskedValue(),
	})
	assert.Equal(t, []string{"return:r1", "ord-1", "b", "s", "r1", "VND"}, []string{got.GetUndoId(), got.GetOrderId(), got.GetBuyerId(), got.GetSellerId(), got.GetReturnId(), got.GetCurrency()})
	assert.Equal(t, int32(2), got.GetSeq())
	assert.Equal(t, orderv1.ReturnReason_RETURN_REASON_DEFECTIVE, got.GetReturnReason())
	assert.Zero(t, got.GetCancelReason())
	assert.True(t, got.GetAllGoodsUndone())
	assert.True(t, at.Equal(got.GetDecidedAt().AsTime()))
	assert.True(t, at.Equal(got.GetSalePaidAt().AsTime()))
	assert.Len(t, got.GetOrderItems(), 1)
}

func TestTheEventSaysWhichUndoClosesTheGoods(t *testing.T) {
	for _, closes := range []bool{true, false} {
		_, body, err := events.BuildUndoDecidedOutboxRow(store.DecidedUndo{
			Undo: store.Undo{ID: "cancel:o", OrderID: "o", DecidedAt: time.Now()}, Order: store.Order{ID: "o"}, ClosesGoods: closes,
		})
		require.NoError(t, err)
		var got orderv1.UndoDecided
		require.NoError(t, proto.Unmarshal(body, &got))
		assert.Equal(t, closes, got.GetClosesGoods())
	}
}
