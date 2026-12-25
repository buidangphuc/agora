package events_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/events"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestASettlementOutsideIsNoOrderFact(t *testing.T) {
	ev := &orderv1.ReturnSettledOutside{ReturnId: "r-1", OrderId: "order-1", BuyerId: "buyer-1", SellerId: "seller-1", RefundAmount: 1000}
	rows, ok, err := events.OrderFactsFromEnvelope(hEnvelope(t, "evt-1", "platform.order.v1.ReturnSettledOutside", hMarshal(t, ev)))
	require.NoError(t, err)
	require.False(t, ok)
	require.Empty(t, rows)
}
