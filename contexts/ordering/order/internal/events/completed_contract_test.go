package events_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/events"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestTheCompletedEventMatchesTheGoldenFileThatReferralReads(t *testing.T) {
	completedAt := time.Date(2026, 12, 1, 9, 30, 0, 0, time.UTC)
	windowEnd := completedAt.Add(15 * 24 * time.Hour)
	o := goldenOrder()
	o.CompletedAt, o.ReturnWindowEndsAt = &completedAt, &windowEnd
	o.CompletedBy = int32(orderv1.CompletedBy_COMPLETED_BY_BUYER)
	row, err := events.BuildCompletedOutboxRow(o)
	if err != nil {
		t.Fatal(err)
	}
	testkit.MatchGoldenEvent(t, "testdata/order_completed.golden.json", row.Payload, &eventsv1.EventEnvelope{}, &orderv1.OrderCompleted{})
}
