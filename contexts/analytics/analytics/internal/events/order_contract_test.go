package events_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/events"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestTheSaleAndTheCancelThatOrderProducesBecomeOppositeFacts(t *testing.T) {
	type fact struct {
		listing, seller, buyer, status string
		quantity                       int32
		amount                         int64
	}
	soldAt := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	for name, tc := range map[string]struct {
		payload proto.Message
		want    []fact
	}{
		"order_paid": {&orderv1.OrderPaidEvent{}, []fact{
			{"listing-1", "seller-1", "buyer-1", "PAID", 2, 200000},
			{"listing-2", "seller-1", "buyer-1", "PAID", 1, 100000},
		}},
		"undo_decided_cancel_provider": {&orderv1.UndoDecided{}, []fact{
			{"listing-1", "seller-1", "buyer-1", "CANCELLED", -2, -200000},
			{"listing-2", "seller-1", "buyer-1", "CANCELLED", -1, -100000},
		}},
	} {
		t.Run(name, func(t *testing.T) {
			value := testkit.GoldenEvent(t, "../../../../ordering/order/internal/events/testdata/"+name+".golden.json", &eventsv1.EventEnvelope{}, tc.payload)
			rows, ok, err := events.OrderFactsFromEnvelope(value)
			require.NoError(t, err)
			require.True(t, ok)
			got := make([]fact, 0, len(rows))
			for _, r := range rows {
				got = append(got, fact{r.ListingID, r.SellerID, r.BuyerID, string(r.Status), r.Quantity, r.LineAmount})
				assert.True(t, soldAt.Equal(r.OccurredAt), "occurred at %v", r.OccurredAt)
			}
			assert.Equal(t, tc.want, got)
		})
	}
}
