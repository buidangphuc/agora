package events_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/events"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
)

func TestPurchaseEnvelopeKeepsTransactionID(t *testing.T) {
	value := wrap(t, events.TrackingEventType, &analyticsv1.TrackingEvent{
		EventType:     analyticsv1.EventType_EVENT_TYPE_PURCHASE,
		TransactionId: "o-1",
		Currency:      "VND",
		Value:         500000,
	}, nil, time.Date(2026, 9, 2, 10, 30, 0, 0, time.UTC))

	rec, ok, err := events.RecordFromEnvelope(value)
	if err != nil || !ok {
		t.Fatalf("RecordFromEnvelope: ok=%v err=%v", ok, err)
	}
	if rec.EventType != "purchase" || rec.TransactionID != "o-1" || rec.Currency != "VND" || rec.Value != 500000 {
		t.Errorf("record = %q %q %q %d, want purchase o-1 VND 500000", rec.EventType, rec.TransactionID, rec.Currency, rec.Value)
	}
}
