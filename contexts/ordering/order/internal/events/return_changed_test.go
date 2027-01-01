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
