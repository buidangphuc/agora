package events_test

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
)

func TestTheEventsOfEngagementAreRead(t *testing.T) {
	for name, want := range map[string]struct {
		end      store.HoldEnd
		version  int32
		refunded int64
	}{
		"opened":           {"", 1, 0},
		"investigating":    {"", 2, 0},
		"rejected":         {store.HoldDisputeRejected, 2, 0},
		"ruled_for_seller": {store.HoldRuledForSeller, 3, 0},
		"ruled_part":       {store.HoldRuledForBuyer, 3, 50000},
		"ruled_whole":      {store.HoldRuledForBuyer, 3, 400000},
	} {
		t.Run(name, func(t *testing.T) {
			e := newDEnv(t)
			e.order("order-7", true)
			e.ret("return-7", "order-7", 400000, store.ReturnStatusRejected)
			value := testkit.GoldenEvent(t, "../../../../community/engagement/internal/events/testdata/dispute_changed_"+name+".golden.json",
				&eventsv1.EventEnvelope{}, &engagementv1.DisputeChanged{})

			mustOK(t, e.h.Handle(context.Background(), consume.Record{Topic: "engagement.events", Key: []byte("dispute-1"), Value: value}))

			hold := e.hold("return-7")
			assert.Equal(t, "dispute-1", hold.DisputeID)
			assert.Equal(t, want.version, hold.Version)
			assert.Equal(t, want.end, hold.End)
			assert.Equal(t, want.end == "", hold.ClosedAt == nil)
			rows := e.refundRows("return-7")
			if want.refunded == 0 {
				assert.Equal(t, store.ReturnStatusRejected, e.status("return-7"))
				assert.Empty(t, rows)
				assert.Zero(t, e.audit.n())
				return
			}
			require.Len(t, rows, 1)
			assert.Equal(t, want.refunded, rows[0].GetValue())
			require.Equal(t, 1, e.audit.n())
			assert.Equal(t, "staff-1", e.audit.calls[0].ActorID)
		})
	}
}
