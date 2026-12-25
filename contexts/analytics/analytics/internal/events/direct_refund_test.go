package events_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/events"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/fake"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestADirectRefundGivesTheRowsOfAReturn(t *testing.T) {
	ev := cRefunded("r1", cLines(), 500000, 200000, 300000)
	assert.Equal(t, cRefundFacts(t, ev), cDirectFacts(t, ev))
}

func TestACancelAfterADirectRefundReversesOnlyTheRest(t *testing.T) {
	const goods = 499999
	for _, refunded := range []int64{1, 100000, 333333, goods - 1, goods, goods + 35000} {
		cancelled := cCancelled(orderv1.OrderStatus_ORDER_STATUS_PAID)
		cancelled.GoodsAmount, cancelled.RefundedAmount = goods, refunded
		reversal, ok, err := events.OrderFactsFromEnvelope(hEnvelope(t, "evt-c", cCancelledType, hMarshal(t, cancelled)))
		require.NoError(t, err)
		require.True(t, ok)
		refund := cDirectFacts(t, cRefunded("r1", cLines(), goods, refunded, refunded))

		for i, l := range cLines() {
			assert.Equal(t, -int64(l.GetQuantity())*l.GetUnitPrice(), refund[i].LineAmount+reversal[i].LineAmount, "refunded %d, line %d", refunded, i)
			assert.Equal(t, -l.GetQuantity(), refund[i].Quantity+reversal[i].Quantity, "refunded %d, line %d", refunded, i)
			assert.LessOrEqual(t, reversal[i].LineAmount, int64(0))
		}
	}
}

func TestACancelThatNamesARefundWithoutAGoodsValueIsADecodeFailure(t *testing.T) {
	cancelled := cCancelled(orderv1.OrderStatus_ORDER_STATUS_PAID)
	cancelled.RefundedAmount = 100000
	rows, ok, err := events.OrderFactsFromEnvelope(hEnvelope(t, "evt-c", cCancelledType, hMarshal(t, cancelled)))
	require.Error(t, err)
	assert.False(t, ok)
	assert.Empty(t, rows)
}

func TestARefundWithoutASaleCorrectsNothing(t *testing.T) {
	buf, fp := hLogging(t)
	w := &hCounterWriter{Writer: fake.New()}
	h := events.NewBatchHandler(w, fp, logx.NewTo(buf, hRuntime(), "test"))
	ev := cDirect(cRefunded("r1", cLines(), 500000, 200000, 200000))
	ev.NoSale, ev.PaidAt = true, nil
	rec := consume.Record{Topic: "order.events", Key: []byte("order-1"), Value: hEnvelope(t, "evt-r", cDirectType, hMarshal(t, ev))}
	require.NoError(t, h(context.Background(), []consume.Record{rec}))
	assert.Empty(t, w.OrderFactRows())
	assert.Zero(t, w.failures)
}
