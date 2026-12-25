package export_test

import (
	"context"
	"log/slog"
	"path/filepath"
	"testing"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/events"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/export"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
)

func decodedView(t *testing.T, id string, consent *analyticsv1.ConsentState) *warehouse.TrackingRecord {
	t.Helper()
	payload, err := proto.Marshal(&analyticsv1.TrackingEvent{
		EventType: analyticsv1.EventType_EVENT_TYPE_VIEW,
		ListingId: "l-1",
		Consent:   consent,
	})
	if err != nil {
		t.Fatalf("marshal event: %v", err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId: id, Type: events.TrackingEventType, OccurredAt: timestamppb.Now(), Payload: payload,
	})
	if err != nil {
		t.Fatalf("marshal envelope: %v", err)
	}
	rec, ok, err := events.RecordFromEnvelope(value)
	if err != nil || !ok {
		t.Fatalf("RecordFromEnvelope: ok=%v err=%v", ok, err)
	}
	return rec
}

func TestExport_RefusedPersonalisationIsExportedAsDenied(t *testing.T) {
	ctx := context.Background()
	w := openWriter(t)
	if err := w.Write(ctx, []*warehouse.TrackingRecord{
		decodedView(t, "refused", &analyticsv1.ConsentState{Version: 1, Analytics: true, Personalization: false}),
		decodedView(t, "granted", &analyticsv1.ConsentState{Version: 1, Analytics: true, Personalization: true}),
	}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	path := filepath.Join(t.TempDir(), "tracking_events.parquet")
	if err := export.Cycle(ctx, w, path, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("Cycle: %v", err)
	}
	for _, target := range export.Targets(path)[:2] {
		for id, want := range map[string]bool{"refused": false, "granted": true} {
			var personalization bool
			var version int
			if err := w.DB().QueryRowContext(ctx,
				"SELECT consent_personalization, consent_version FROM read_parquet('"+target.Path+"') WHERE event_id = ?", id).
				Scan(&personalization, &version); err != nil {
				t.Fatalf("%s: read %q: %v", target.Relation, id, err)
			}
			if personalization != want || version != 1 {
				t.Errorf("%s: %q = %v version %d, want %v version 1", target.Relation, id, personalization, version, want)
			}
		}
	}
}
