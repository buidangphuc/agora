package export_test

import (
	"context"
	"flag"
	"fmt"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/events"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/export"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
)

var updateCards = flag.Bool("update", false, "write testdata/assistant_cards.parquet")

func cardEvent(t *testing.T, id, buyer string, kind analyticsv1.EventType, placement, reply, listing string) *warehouse.TrackingRecord {
	t.Helper()
	payload, err := proto.Marshal(&analyticsv1.TrackingEvent{
		EventType: kind, ListingId: listing, SessionId: "session-1", AnonymousId: "visitor-1", PagePath: "/assistant",
		Position: 1, PlacementId: placement, ItemListId: placement, ImpressionId: reply, ModelVersion: "mock:v1",
		Consent: &analyticsv1.ConsentState{Version: 1, Analytics: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId: id, Type: events.TrackingEventType, Payload: payload,
		OccurredAt: timestamppb.New(time.Date(2026, 11, 30, 12, 0, 0, 0, time.UTC)),
		Principal:  &commonv1.Principal{Id: buyer, Type: commonv1.PrincipalType_PRINCIPAL_TYPE_USER},
	})
	if err != nil {
		t.Fatal(err)
	}
	rec, ok, err := events.RecordFromEnvelope(value)
	if err != nil || !ok {
		t.Fatalf("RecordFromEnvelope: ok=%v err=%v", ok, err)
	}
	return rec
}

func exportCards(t *testing.T, w *duckdb.Writer) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), "tracking_events.parquet")
	if err := export.Once(context.Background(), w, warehouse.TableName, path); err != nil {
		t.Fatalf("Once: %v", err)
	}
	return path
}

func cardRows(t *testing.T, w *duckdb.Writer, path string) []string {
	t.Helper()
	rows, err := w.DB().QueryContext(context.Background(),
		"SELECT CAST(COLUMNS(* EXCLUDE (ingested_at)) AS VARCHAR) FROM read_parquet('"+path+"') ORDER BY event_id")
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	defer rows.Close()
	names, err := rows.Columns()
	if err != nil {
		t.Fatal(err)
	}
	var out []string
	for rows.Next() {
		cells := make([]any, len(names))
		for i := range cells {
			cells[i] = new(*string)
		}
		if err := rows.Scan(cells...); err != nil {
			t.Fatal(err)
		}
		var line strings.Builder
		for i, cell := range cells {
			value := "<null>"
			if text := *cell.(**string); text != nil {
				value = *text
			}
			fmt.Fprintf(&line, "%s=%s ", names[i], value)
		}
		out = append(out, line.String())
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAssistantCardsAreExportedAsEvalReadsThem(t *testing.T) {
	const (
		golden     = "testdata/assistant_cards.parquet"
		inAnswer   = "assistant.suggestions"
		impression = analyticsv1.EventType_EVENT_TYPE_IMPRESSION
		click      = analyticsv1.EventType_EVENT_TYPE_CLICK
	)
	w := openWriter(t)
	if err := w.Write(context.Background(), []*warehouse.TrackingRecord{
		cardEvent(t, "e01", "buyer-1", impression, inAnswer, "reply-clicked", "listing-1"),
		cardEvent(t, "e02", "buyer-1", impression, inAnswer, "reply-clicked", "listing-2"),
		cardEvent(t, "e03", "buyer-1", click, inAnswer, "reply-clicked", "listing-1"),
		cardEvent(t, "e03", "buyer-1", click, inAnswer, "reply-clicked", "listing-1"),
		cardEvent(t, "e04", "buyer-1", click, inAnswer, "reply-clicked", "listing-2"),
		cardEvent(t, "e05", "buyer-1", impression, inAnswer, "reply-seen", "listing-3"),
		cardEvent(t, "e06", "buyer-1", impression, inAnswer, "reply-other-list", "listing-4"),
		cardEvent(t, "e07", "buyer-1", click, "search.results", "reply-other-list", "listing-4"),
	}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	path := exportCards(t, w)
	if *updateCards {
		body, err := os.ReadFile(path)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(golden, body, 0o600); err != nil {
			t.Fatal(err)
		}
	}

	const hint = "; run this test with -update and then the tests of contexts/ai/eval/internal/analytics"
	if got, want := parquetSchema(t, w, path), parquetSchema(t, w, golden); !reflect.DeepEqual(got, want) {
		t.Errorf("exported columns = %v, %s has %v%s", got, golden, want, hint)
	}
	got, want := cardRows(t, w, path), cardRows(t, w, golden)
	if len(got) != 7 {
		t.Errorf("exported rows = %d, want 7: a click delivered twice is stored once", len(got))
	}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("exported rows = %v, %s has %v%s", got, golden, want, hint)
	}
}

func TestAnErasedBuyerLeavesTheExportedCardClicks(t *testing.T) {
	w := openWriter(t)
	ctx := context.Background()
	click := func(id string) *warehouse.TrackingRecord {
		return cardEvent(t, id, "buyer-erased", analyticsv1.EventType_EVENT_TYPE_CLICK, "assistant.suggestions", "reply-1", "listing-1")
	}
	if err := w.Write(ctx, []*warehouse.TrackingRecord{click("before")}); err != nil {
		t.Fatal(err)
	}
	if n := parquetMentions(t, w, exportCards(t, w), "buyer-erased"); n != 1 {
		t.Fatalf("rows of the buyer before the erasure = %d, want 1", n)
	}
	if _, err := w.EraseUser(ctx, "buyer-erased"); err != nil {
		t.Fatal(err)
	}
	if err := w.Write(ctx, []*warehouse.TrackingRecord{click("late")}); err != nil {
		t.Fatal(err)
	}
	path := exportCards(t, w)
	for _, id := range []string{"buyer-erased", "session-1", "visitor-1"} {
		if n := parquetMentions(t, w, path, id); n != 0 {
			t.Errorf("%q is in %d exported rows after the erasure", id, n)
		}
	}
	if rows := cardRows(t, w, path); len(rows) != 2 {
		t.Errorf("exported rows = %d, want 2 without the buyer", len(rows))
	}
}
