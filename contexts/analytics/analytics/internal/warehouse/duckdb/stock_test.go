package duckdb

import (
	"context"
	"log/slog"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"google.golang.org/protobuf/proto"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/kafkax"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/events"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

type stockUnit struct {
	listing, variant string
	stock            int32
}

type spell struct {
	variant string
	stock   int32
	from    string
	to      string
}

func stockAt(clock string) time.Time {
	at, err := time.Parse("2006-01-02 15:04", "2026-10-01 "+clock)
	if err != nil {
		panic(err)
	}
	return at
}

func stockWriter(t *testing.T) *Writer {
	t.Helper()
	w, err := Open(context.Background(), filepath.Join(t.TempDir(), "analytics.duckdb"))
	if err != nil {
		t.Fatalf("Open: %v", err)
	}
	t.Cleanup(func() { _ = w.Close() })
	return w
}

func stockFact(envelope, listing, variant string, stock int32, full bool, clock string) *warehouse.StockFactRecord {
	return &warehouse.StockFactRecord{
		EventID: envelope + "/" + variant, ListingID: listing, VariantID: variant, Stock: stock, FullListing: full, OccurredAt: stockAt(clock),
	}
}

func stockWrite(t *testing.T, w *Writer, facts ...*warehouse.StockFactRecord) {
	t.Helper()
	if err := w.WriteStockFacts(context.Background(), facts); err != nil {
		t.Fatalf("WriteStockFacts: %v", err)
	}
}

func stockRecord(t *testing.T, id, eventType, clock string, payload proto.Message) consume.Record {
	t.Helper()
	body, err := proto.Marshal(payload)
	if err != nil {
		t.Fatal(err)
	}
	value, err := proto.Marshal(&eventsv1.EventEnvelope{EventId: id, Type: eventType, Payload: body, OccurredAt: timestamppb.New(stockAt(clock))})
	if err != nil {
		t.Fatal(err)
	}
	return consume.Record{Topic: "listing.events", Value: value}
}

func stockEdit(t *testing.T, id, clock string, stock int32, variants ...*listingv1.Variant) consume.Record {
	t.Helper()
	return stockRecord(t, id, events.ListingChangedEventType, clock, &listingv1.ListingChanged{
		Listing:    &listingv1.Listing{Id: "L1", SellerId: "seller-1", Stock: stock, Variants: variants},
		ChangeType: listingv1.ChangeType_CHANGE_TYPE_UPDATED,
	})
}

func stockHold(t *testing.T, id, clock string, stock int32, variants ...*listingv1.Variant) consume.Record {
	t.Helper()
	return stockRecord(t, id, "platform.listing.v1.ListingStockChanged", clock,
		&listingv1.ListingStockChanged{ListingId: "L1", Stock: stock, Variants: variants})
}

func stockConsume(t *testing.T, w *Writer, records ...consume.Record) {
	t.Helper()
	fp, err := kafkax.NewFingerprinter("s1")
	if err != nil {
		t.Fatal(err)
	}
	h := events.NewListingHandler(w, fp, slog.New(slog.DiscardHandler))
	if err := h(context.Background(), records); err != nil {
		t.Fatalf("listing handler: %v", err)
	}
}

func stockCurrent(t *testing.T, w *Writer) []stockUnit {
	t.Helper()
	rows, err := w.DB().Query("SELECT listing_id, variant_id, stock FROM stock_current ORDER BY listing_id, variant_id")
	if err != nil {
		t.Fatalf("stock_current: %v", err)
	}
	defer rows.Close()
	var out []stockUnit
	for rows.Next() {
		var u stockUnit
		if err := rows.Scan(&u.listing, &u.variant, &u.stock); err != nil {
			t.Fatal(err)
		}
		out = append(out, u)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func stockSpells(t *testing.T, w *Writer) []spell {
	t.Helper()
	rows, err := w.DB().Query(`SELECT variant_id, stock, strftime(started_at, '%H:%M'), COALESCE(strftime(ended_at, '%H:%M'), '')
FROM stock_spells ORDER BY listing_id, variant_id, started_at`)
	if err != nil {
		t.Fatalf("stock_spells: %v", err)
	}
	defer rows.Close()
	var out []spell
	for rows.Next() {
		var s spell
		if err := rows.Scan(&s.variant, &s.stock, &s.from, &s.to); err != nil {
			t.Fatal(err)
		}
		out = append(out, s)
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func stockFactCount(t *testing.T, w *Writer, where string) (n int) {
	t.Helper()
	if err := w.DB().QueryRow("SELECT count(*) FROM stock_facts WHERE " + where).Scan(&n); err != nil {
		t.Fatalf("stock_facts: %v", err)
	}
	return n
}

func wantUnits(t *testing.T, w *Writer, want ...stockUnit) {
	t.Helper()
	if got := stockCurrent(t, w); !slices.Equal(got, want) {
		t.Errorf("stock_current = %+v, want %+v", got, want)
	}
}

func TestARedeliveredStockEventAddsNothing(t *testing.T) {
	w := stockWriter(t)
	first := stockEdit(t, "e1", "10:00", 0, &listingv1.Variant{Id: "v1", Stock: 10}, &listingv1.Variant{Id: "v2", Stock: 1})
	second := stockHold(t, "e2", "10:05", 0, &listingv1.Variant{Id: "v1", Stock: 9})

	stockConsume(t, w, first, second)
	stockConsume(t, w, first, second)
	stockConsume(t, w, first, first)

	if got := stockFactCount(t, w, "ingested_at IS NOT NULL"); got != 3 {
		t.Errorf("stock_facts holds %d rows, want 3", got)
	}
}

func TestALateStockEventDoesNotWin(t *testing.T) {
	w := stockWriter(t)
	stockWrite(t, w, stockFact("e2", "L1", "", 2, false, "10:05"))
	stockWrite(t, w, stockFact("e1", "L1", "", 5, false, "10:00"))

	wantUnits(t, w, stockUnit{"L1", "", 2})
}

func TestARemovedVariantLeavesTheView(t *testing.T) {
	w := stockWriter(t)
	stockConsume(t, w, stockEdit(t, "e1", "10:00", 0, &listingv1.Variant{Id: "v1", Stock: 3}, &listingv1.Variant{Id: "v2", Stock: 4}))
	stockConsume(t, w, stockEdit(t, "e2", "11:00", 0, &listingv1.Variant{Id: "v1", Stock: 3}))
	stockConsume(t, w, stockHold(t, "e3", "12:00", 0, &listingv1.Variant{Id: "v2", Stock: 2}))
	stockWrite(t, w, stockFact("o1", "L2", "v9", 8, false, "09:00"))

	wantUnits(t, w, stockUnit{"L1", "v1", 3}, stockUnit{"L2", "v9", 8})
	if got := stockFactCount(t, w, "variant_id = 'v2'"); got != 2 {
		t.Errorf("stock_facts holds %d rows of v2, want 2", got)
	}
}

func TestTwoFullEventsOfOneTimeAreOrderedByEnvelopeID(t *testing.T) {
	w := stockWriter(t)
	stockWrite(t, w,
		stockFact("e2", "L1", "a", 1, true, "10:00"),
		stockFact("e1", "L1", "a", 2, true, "10:00"),
		stockFact("e1", "L1", "zz", 2, true, "10:00"),
	)

	wantUnits(t, w, stockUnit{"L1", "a", 1})
}

func TestAListingThatGetsVariantsIsCountedByVariant(t *testing.T) {
	w := stockWriter(t)
	stockConsume(t, w, stockEdit(t, "e1", "10:00", 7))
	wantUnits(t, w, stockUnit{"L1", "", 7})

	stockConsume(t, w, stockEdit(t, "e2", "11:00", 7, &listingv1.Variant{Id: "v1", Stock: 3}, &listingv1.Variant{Id: "v2", Stock: 4}))
	stockConsume(t, w, stockHold(t, "e3", "12:00", 6))

	wantUnits(t, w, stockUnit{"L1", "v1", 3}, stockUnit{"L1", "v2", 4})
}

func TestSpellsEndWhereTheNextBegins(t *testing.T) {
	w := stockWriter(t)
	stockWrite(t, w,
		stockFact("e4", "L1", "", 0, false, "20:00"),
		stockFact("e1", "L1", "", 3, false, "08:00"),
		stockFact("e3", "L1", "", 5, false, "13:00"),
		stockFact("e2", "L1", "", 0, false, "10:00"),
	)

	want := []spell{{"", 3, "08:00", "10:00"}, {"", 0, "10:00", "13:00"}, {"", 5, "13:00", "20:00"}, {"", 0, "20:00", ""}}
	if got := stockSpells(t, w); !slices.Equal(got, want) {
		t.Errorf("stock_spells = %+v, want %+v", got, want)
	}
}

func TestSpellsAreKeptPerUnit(t *testing.T) {
	w := stockWriter(t)
	stockWrite(t, w,
		stockFact("e1", "L1", "v1", 0, false, "10:00"),
		stockFact("e2", "L1", "v2", 4, false, "11:00"),
		stockFact("e3", "L2", "v1", 6, false, "12:00"),
	)

	want := []spell{{"v1", 0, "10:00", ""}, {"v2", 4, "11:00", ""}, {"v1", 6, "12:00", ""}}
	if got := stockSpells(t, w); !slices.Equal(got, want) {
		t.Errorf("stock_spells = %+v, want %+v", got, want)
	}
}

func TestASpellEndsWhenTheUnitLeavesTheListing(t *testing.T) {
	w := stockWriter(t)
	stockWrite(t, w,
		stockFact("e1", "L1", "", 0, true, "08:00"),
		stockFact("e2", "L1", "v1", 3, true, "10:00"),
		stockFact("e3", "L1", "", 0, true, "15:00"),
	)

	want := []spell{{"", 0, "08:00", "10:00"}, {"", 0, "15:00", ""}, {"v1", 3, "10:00", "15:00"}}
	if got := stockSpells(t, w); !slices.Equal(got, want) {
		t.Errorf("stock_spells = %+v, want %+v", got, want)
	}
}

func TestAFullEventOfOneTimeEndsASpellByEnvelopeID(t *testing.T) {
	w := stockWriter(t)
	stockWrite(t, w,
		stockFact("e1", "L1", "v1", 1, true, "10:00"),
		stockFact("e2", "L1", "v2", 2, true, "10:00"),
	)

	want := []spell{{"v1", 1, "10:00", "10:00"}, {"v2", 2, "10:00", ""}}
	if got := stockSpells(t, w); !slices.Equal(got, want) {
		t.Errorf("stock_spells = %+v, want %+v", got, want)
	}
}
