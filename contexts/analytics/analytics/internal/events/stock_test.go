package events_test

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"google.golang.org/protobuf/proto"

	"github.com/buidangphuc/agora/packages/go/pkg/consume"
	"github.com/buidangphuc/agora/packages/go/pkg/logx"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/events"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

const hStockType = "platform.listing.v1.ListingStockChanged"

func hVariant(id string, stock int32) *listingv1.Variant {
	return &listingv1.Variant{Id: id, Stock: stock}
}

func hHeld(t *testing.T, id, listing string, stock int32, variants ...*listingv1.Variant) consume.Record {
	t.Helper()
	p := hMarshal(t, &listingv1.ListingStockChanged{ListingId: listing, Stock: stock, Variants: variants})
	return consume.Record{Topic: "listing.events", Key: []byte(listing), Value: hEnvelope(t, id, hStockType, p)}
}

func hEdited(t *testing.T, id, listing string, ct listingv1.ChangeType, stock int32, variants ...*listingv1.Variant) consume.Record {
	t.Helper()
	lc := &listingv1.ListingChanged{
		Listing:    &listingv1.Listing{Id: listing, SellerId: "seller-" + listing, Stock: stock, Variants: variants},
		ChangeType: ct,
	}
	return consume.Record{Topic: "listing.events", Key: []byte(listing), Value: hEnvelope(t, id, hListingType, hMarshal(t, lc))}
}

func hStockFacts(t *testing.T, rec consume.Record) []warehouse.StockFactRecord {
	t.Helper()
	facts, ok, err := events.StockFactsFromEnvelope(rec.Value)
	require.NoError(t, err)
	require.True(t, ok)
	out := make([]warehouse.StockFactRecord, len(facts))
	for i, f := range facts {
		out[i] = *f
	}
	return out
}

func TestAHoldGivesOneRowPerChangedVariant(t *testing.T) {
	got := hStockFacts(t, hHeld(t, "e1", "lst-1", 9, hVariant("v1", 4)))

	assert.Equal(t, []warehouse.StockFactRecord{
		{EventID: "e1/v1", ListingID: "lst-1", VariantID: "v1", Stock: 4, OccurredAt: hAt},
	}, got)
}

func TestAnEditGivesOneRowPerVariant(t *testing.T) {
	got := hStockFacts(t, hEdited(t, "e1", "lst-1", listingv1.ChangeType_CHANGE_TYPE_UPDATED, 10, hVariant("v1", 10), hVariant("v2", 0)))

	assert.Equal(t, []warehouse.StockFactRecord{
		{EventID: "e1/v1", ListingID: "lst-1", VariantID: "v1", Stock: 10, FullListing: true, OccurredAt: hAt},
		{EventID: "e1/v2", ListingID: "lst-1", VariantID: "v2", Stock: 0, FullListing: true, OccurredAt: hAt},
	}, got)
}

func TestAListingWithoutVariantsHasOneSeries(t *testing.T) {
	edit := hStockFacts(t, hEdited(t, "e1", "lst-1", listingv1.ChangeType_CHANGE_TYPE_CREATED, 7))
	hold := hStockFacts(t, hHeld(t, "e2", "lst-1", 6))

	assert.Equal(t, []warehouse.StockFactRecord{{EventID: "e1/", ListingID: "lst-1", Stock: 7, FullListing: true, OccurredAt: hAt}}, edit)
	assert.Equal(t, []warehouse.StockFactRecord{{EventID: "e2/", ListingID: "lst-1", Stock: 6, OccurredAt: hAt}}, hold)
}

func TestADeletedListingAddsNoStock(t *testing.T) {
	buf, fp := hLogging(t)
	w := &hListingWriter{}
	h := events.NewListingHandler(w, fp, logx.NewTo(buf, hRuntime(), "test"))

	require.NoError(t, h(context.Background(), []consume.Record{
		hEdited(t, "e1", "lst-1", listingv1.ChangeType_CHANGE_TYPE_DELETED, 7, hVariant("v1", 7)),
	}))

	assert.Empty(t, w.stock)
	require.Len(t, w.rows, 1)
	assert.Equal(t, listingv1.ListingStatus_LISTING_STATUS_DELETED.String(), w.rows[0].Status)
}

func TestANegativeStockIsDeadLettered(t *testing.T) {
	updated := listingv1.ChangeType_CHANGE_TYPE_UPDATED
	cases := map[string]consume.Record{
		"hold of the listing":    hHeld(t, "e1", "lst-bad", -1),
		"hold of a variant":      hHeld(t, "e1", "lst-bad", 3, hVariant("v1", 2), hVariant("v2", -1)),
		"edit of the listing":    hEdited(t, "e1", "lst-bad", updated, -1),
		"edit of a variant":      hEdited(t, "e1", "lst-bad", updated, 3, hVariant("v1", -1)),
		"edit, listing negative": hEdited(t, "e1", "lst-bad", updated, -1, hVariant("v1", 2)),
	}
	for name, bad := range cases {
		t.Run(name, func(t *testing.T) {
			buf, fp := hLogging(t)
			w := &hListingWriter{}
			h := events.NewListingHandler(w, fp, logx.NewTo(buf, hRuntime(), "test"))

			requireOnlyBad(t, h(context.Background(), []consume.Record{bad, hEdited(t, "e2", "lst-ok", updated, 5)}), 0)

			require.Len(t, w.stock, 1)
			assert.Equal(t, "lst-ok", w.stock[0].ListingID)
			require.Len(t, w.rows, 1)
			assert.Equal(t, "lst-ok", w.rows[0].ListingID)
			assert.Contains(t, buf.String(), fp.Of([]byte("lst-bad")))
			assert.NotContains(t, buf.String(), "lst-bad")
		})
	}
}

func TestStockFactsFromEnvelope_RefusesAndSkips(t *testing.T) {
	_, _, err := events.StockFactsFromEnvelope(hHeld(t, "e1", "", 1).Value)
	assert.Error(t, err, "a hold without a listing id")

	_, _, err = events.StockFactsFromEnvelope(hHeld(t, "", "lst-1", 1).Value)
	assert.Error(t, err, "rows without an event id")

	facts, _, err := events.StockFactsFromEnvelope(hEdited(t, "e1", "", listingv1.ChangeType_CHANGE_TYPE_UPDATED, 1).Value)
	require.NoError(t, err)
	assert.Empty(t, facts, "an edit without a listing id")

	_, ok, err := events.StockFactsFromEnvelope(hEnvelope(t, "e1", "platform.other.v1.Thing", nil))
	require.NoError(t, err)
	assert.False(t, ok, "another envelope type")

	_, _, err = events.StockFactsFromEnvelope(hEnvelope(t, "e1", hStockType, []byte(hCorruptPayload)))
	assert.Error(t, err, "a broken payload")
}

func TestStockFactsFromEnvelope_WithoutATimeUsesTheArrival(t *testing.T) {
	value, err := proto.Marshal(&eventsv1.EventEnvelope{
		EventId: "e1", Type: hStockType, Payload: hMarshal(t, &listingv1.ListingStockChanged{ListingId: "lst-1", Stock: 1}),
	})
	require.NoError(t, err)
	before := time.Now().UTC()

	facts, _, err := events.StockFactsFromEnvelope(value)

	require.NoError(t, err)
	require.Len(t, facts, 1)
	assert.WithinRange(t, facts[0].OccurredAt, before, time.Now().UTC())
}

type hFailingStockOnce struct {
	*duckdb.Writer
	err error
}

func (w *hFailingStockOnce) WriteStockFacts(ctx context.Context, b []*warehouse.StockFactRecord) error {
	if err := w.err; err != nil {
		w.err = nil
		return err
	}
	return w.Writer.WriteStockFacts(ctx, b)
}

func TestAFailedStockWriteIsRetried(t *testing.T) {
	ctx := context.Background()
	db, err := duckdb.Open(ctx, filepath.Join(t.TempDir(), "analytics.duckdb"))
	require.NoError(t, err)
	t.Cleanup(func() { _ = db.Close() })
	boom := errors.New("duckdb busy")
	buf, fp := hLogging(t)
	h := events.NewListingHandler(&hFailingStockOnce{Writer: db, err: boom}, fp, logx.NewTo(buf, hRuntime(), "test"))
	batch := []consume.Record{hEdited(t, "e1", "lst-1", listingv1.ChangeType_CHANGE_TYPE_UPDATED, 3)}
	count := func(table string) (n int) {
		require.NoError(t, db.DB().QueryRow("SELECT count(*) FROM "+table).Scan(&n))
		return n
	}

	err = h(ctx, batch)

	require.ErrorIs(t, err, boom)
	var partial consume.PartialError
	assert.False(t, errors.As(err, &partial), "a failed write names no record")
	assert.Equal(t, 1, count(warehouse.ListingSellersTableName))

	require.NoError(t, h(ctx, batch))
	assert.Equal(t, 1, count(warehouse.ListingSellersTableName))
	assert.Equal(t, 1, count(warehouse.StockFactsTableName))
}
