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

func TestBuildUndoProgressedOutboxRow(t *testing.T) {
	at := time.Date(2026, 12, 3, 8, 0, 0, 0, time.UTC)
	ret := store.OrderReturn{ID: "ret-1", OrderID: "ord-1", BuyerID: "b", SellerID: "s"}
	u := store.Undo{
		ID: "rpc:r1", OrderID: "ord-1", ReturnID: "ret-1", Money: 900, Xu: 100, MoneyStateAt: at,
		MoneyState: orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID,
	}

	row, err := events.BuildUndoProgressedOutboxRow(u, ret, orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES)
	require.NoError(t, err)
	assert.Equal(t, "undo-progressed:rpc:r1:seller_says_paid", row.EventID)
	assert.Equal(t, "ord-1", row.AggregateID)
	assert.Equal(t, "platform.order.v1.UndoProgressed", row.EventType)
	var env eventsv1.EventEnvelope
	require.NoError(t, proto.Unmarshal(row.Payload, &env))
	assert.Equal(t, row.EventID, env.GetEventId())
	assert.Equal(t, at, env.GetOccurredAt().AsTime())
	var got orderv1.UndoProgressed
	require.NoError(t, proto.Unmarshal(env.GetPayload(), &got))
	want := &orderv1.UndoProgressed{
		UndoId: "rpc:r1", OrderId: "ord-1", BuyerId: "b", SellerId: "s", ReturnId: "ret-1",
		MoneyState:         orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID,
		PreviousMoneyState: orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_OWES,
		Money:              900, Xu: 100, ChangedAt: env.GetOccurredAt(),
	}
	assert.True(t, proto.Equal(want, &got), "got %v", &got)
}
