package app_test

import (
	"context"
	"database/sql"
	"encoding/json"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/twmb/franz-go/pkg/kgo"
	"github.com/twmb/franz-go/pkg/kmsg"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/app"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/config"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	eventsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/events/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

const replayWithin = 90 * time.Second

var (
	replayT1 = time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	replayT2 = time.Date(2026, 10, 2, 12, 0, 0, 0, time.UTC)
)

type replayRow struct {
	Seller    string
	Status    sql.NullString
	UpdatedAt time.Time
}

func listingEvent(t *testing.T, id string, status listingv1.ListingStatus, at time.Time) *kgo.Record {
	t.Helper()
	lc := &listingv1.ListingChanged{
		Listing:    &listingv1.Listing{Id: id, SellerId: "seller-" + id, CategoryId: "cat-books", Price: 125000, Status: status},
		ChangeType: listingv1.ChangeType_CHANGE_TYPE_UPDATED,
	}
	value := marshal(t, &eventsv1.EventEnvelope{
		EventId:    "evt-" + id + "-" + at.Format(time.RFC3339),
		Type:       "platform.listing.v1.ListingChanged",
		Payload:    marshal(t, lc),
		OccurredAt: timestamppb.New(at),
		Principal:  &commonv1.Principal{Id: "seller-" + id, Type: commonv1.PrincipalType_PRINCIPAL_TYPE_USER},
	})
	return &kgo.Record{Key: []byte(id), Value: value}
}

func seedRows(t *testing.T, path string, recs ...*warehouse.ListingSellerRecord) {
	t.Helper()
	w, err := duckdb.Open(context.Background(), path)
	require.NoError(t, err)
	require.NoError(t, w.UpsertListingSellers(context.Background(), recs))
	require.NoError(t, w.Close())
}

func readRows(t *testing.T, path string) map[string]replayRow {
	t.Helper()
	w, err := duckdb.Open(context.Background(), path)
	require.NoError(t, err)
	defer w.Close()
	rows, err := w.DB().QueryContext(context.Background(), "SELECT listing_id, seller_id, status, updated_at FROM listing_sellers")
	require.NoError(t, err)
	defer rows.Close()
	out := map[string]replayRow{}
	for rows.Next() {
		var id string
		var r replayRow
		require.NoError(t, rows.Scan(&id, &r.Seller, &r.Status, &r.UpdatedAt))
		r.UpdatedAt = r.UpdatedAt.UTC()
		out[id] = r
	}
	require.NoError(t, rows.Err())
	return out
}

func runReplay(t *testing.T, s config.Settings) error {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), replayWithin)
	defer cancel()
	err := app.RunListingReplay(ctx, s)
	if err == nil {
		require.NoError(t, ctx.Err())
	}
	return err
}

func commitOffset(t *testing.T, brokers, group, topic string, offset int64) {
	t.Helper()
	cl, err := kgo.NewClient(kgo.SeedBrokers(brokers), kgo.ConsumerGroup(group), kgo.ConsumeTopics(topic), kgo.DisableAutoCommit())
	require.NoError(t, err)
	defer cl.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cl.PollFetches(ctx)
	cl.CommitOffsetsSync(ctx, map[string]map[int32]kgo.EpochOffset{
		topic: {0: {Offset: offset, Epoch: -1}},
	}, func(_ *kgo.Client, _ *kmsg.OffsetCommitRequest, _ *kmsg.OffsetCommitResponse, err error) {
		require.NoError(t, err)
	})
}

func TestListingReplay_FillsStatusForAllListings(t *testing.T) {
	brokers := testkit.Redpanda(t)
	s := baseSettings(t, brokers, nil)
	seedRows(t, s.Warehouse.DuckDBPath,
		&warehouse.ListingSellerRecord{ListingID: "L1", SellerID: "seller-L1", UpdatedAt: replayT1},
		&warehouse.ListingSellerRecord{ListingID: "L2", SellerID: "seller-L2", UpdatedAt: replayT1},
		&warehouse.ListingSellerRecord{ListingID: "L3", SellerID: "seller-L3", UpdatedAt: replayT1},
	)
	produce(t, brokers, s.Kafka.ListingTopic,
		listingEvent(t, "L1", listingv1.ListingStatus_LISTING_STATUS_PUBLISHED, replayT1),
		listingEvent(t, "L2", listingv1.ListingStatus_LISTING_STATUS_BANNED, replayT1),
		listingEvent(t, "L3", listingv1.ListingStatus_LISTING_STATUS_PUBLISHED, replayT1),
		listingEvent(t, "L3", listingv1.ListingStatus_LISTING_STATUS_HELD, replayT2),
	)

	require.NoError(t, runReplay(t, s))

	got := readRows(t, s.Warehouse.DuckDBPath)
	require.Len(t, got, 3)
	assert.Equal(t, "LISTING_STATUS_PUBLISHED", got["L1"].Status.String)
	assert.Equal(t, "LISTING_STATUS_BANNED", got["L2"].Status.String)
	assert.Equal(t, "LISTING_STATUS_HELD", got["L3"].Status.String)
	for _, r := range got {
		assert.True(t, r.Status.Valid)
	}
}

func TestListingReplay_UsesOwnGroup(t *testing.T) {
	brokers := testkit.Redpanda(t)
	s := baseSettings(t, brokers, nil)
	require.NotEmpty(t, s.Kafka.ListingReplayGroup)
	require.NotEqual(t, s.Kafka.ListingConsumerGroup, s.Kafka.ListingReplayGroup)

	produce(t, brokers, s.Kafka.ListingTopic,
		listingEvent(t, "L1", listingv1.ListingStatus_LISTING_STATUS_PUBLISHED, replayT1),
		listingEvent(t, "L2", listingv1.ListingStatus_LISTING_STATUS_PUBLISHED, replayT1),
		listingEvent(t, "L3", listingv1.ListingStatus_LISTING_STATUS_PUBLISHED, replayT1),
	)
	commitOffset(t, brokers, s.Kafka.ListingConsumerGroup, s.Kafka.ListingTopic, 1)
	before := committedOffset(t, brokers, s.Kafka.ListingConsumerGroup, s.Kafka.ListingTopic)
	require.Equal(t, int64(1), before)

	require.NoError(t, runReplay(t, s))

	assert.Equal(t, before, committedOffset(t, brokers, s.Kafka.ListingConsumerGroup, s.Kafka.ListingTopic))
	assert.Len(t, readRows(t, s.Warehouse.DuckDBPath), 3)
}

func TestListingReplay_Idempotent(t *testing.T) {
	brokers := testkit.Redpanda(t)
	s := baseSettings(t, brokers, nil)
	produce(t, brokers, s.Kafka.ListingTopic,
		listingEvent(t, "L1", listingv1.ListingStatus_LISTING_STATUS_PUBLISHED, replayT1),
		listingEvent(t, "L2", listingv1.ListingStatus_LISTING_STATUS_BANNED, replayT1),
	)

	require.NoError(t, runReplay(t, s))
	first := readRows(t, s.Warehouse.DuckDBPath)
	require.Len(t, first, 2)

	require.NoError(t, runReplay(t, s))
	assert.Equal(t, first, readRows(t, s.Warehouse.DuckDBPath))
}

func TestListingReplay_DoesNotRegressNewerRow(t *testing.T) {
	brokers := testkit.Redpanda(t)
	s := baseSettings(t, brokers, nil)
	seedRows(t, s.Warehouse.DuckDBPath,
		&warehouse.ListingSellerRecord{ListingID: "L1", SellerID: "seller-L1", Status: "LISTING_STATUS_BANNED", UpdatedAt: replayT2},
	)
	produce(t, brokers, s.Kafka.ListingTopic,
		listingEvent(t, "L1", listingv1.ListingStatus_LISTING_STATUS_PUBLISHED, replayT1),
	)

	require.NoError(t, runReplay(t, s))

	got := readRows(t, s.Warehouse.DuckDBPath)
	require.Len(t, got, 1)
	assert.Equal(t, "LISTING_STATUS_BANNED", got["L1"].Status.String)
	assert.True(t, replayT2.Equal(got["L1"].UpdatedAt))
}

func TestListingReplay_BrokerDownExitsNonZero(t *testing.T) {
	s := baseSettings(t, closedBroker(t), nil)
	seedRows(t, s.Warehouse.DuckDBPath,
		&warehouse.ListingSellerRecord{ListingID: "L1", SellerID: "seller-L1", UpdatedAt: replayT1},
	)
	before := readRows(t, s.Warehouse.DuckDBPath)

	err := runReplay(t, s)

	require.Error(t, err)
	assert.Equal(t, before, readRows(t, s.Warehouse.DuckDBPath))
}

func TestListingReplay_SkipsMalformedRecord(t *testing.T) {
	brokers := testkit.Redpanda(t)
	s := baseSettings(t, brokers, nil)
	produce(t, brokers, s.Kafka.ListingTopic,
		listingEvent(t, "L1", listingv1.ListingStatus_LISTING_STATUS_PUBLISHED, replayT1),
		&kgo.Record{Key: []byte("bad"), Value: []byte{0xff, 0xff, 0xff, 0xff, 0x01}},
		listingEvent(t, "L2", listingv1.ListingStatus_LISTING_STATUS_BANNED, replayT1),
	)

	require.NoError(t, runReplay(t, s))

	got := readRows(t, s.Warehouse.DuckDBPath)
	require.Len(t, got, 2)
	assert.Equal(t, "LISTING_STATUS_PUBLISHED", got["L1"].Status.String)
	assert.Equal(t, "LISTING_STATUS_BANNED", got["L2"].Status.String)
}

func listingEventOfType(t *testing.T, id string, status listingv1.ListingStatus, ct listingv1.ChangeType, at time.Time) *kgo.Record {
	t.Helper()
	lc := &listingv1.ListingChanged{
		Listing:    &listingv1.Listing{Id: id, SellerId: "seller-" + id, CategoryId: "cat-books", Price: 125000, Status: status},
		ChangeType: ct,
	}
	value := marshal(t, &eventsv1.EventEnvelope{
		EventId:    "evt-" + id + "-" + ct.String(),
		Type:       "platform.listing.v1.ListingChanged",
		Payload:    marshal(t, lc),
		OccurredAt: timestamppb.New(at),
		Principal:  &commonv1.Principal{Id: "seller-" + id, Type: commonv1.PrincipalType_PRINCIPAL_TYPE_USER},
	})
	return &kgo.Record{Key: []byte(id), Value: value}
}

func TestListingReplay_RederivesDeletedStatus(t *testing.T) {
	brokers := testkit.Redpanda(t)
	s := baseSettings(t, brokers, nil)
	seedRows(t, s.Warehouse.DuckDBPath,
		&warehouse.ListingSellerRecord{ListingID: "L1", SellerID: "seller-L1", CategoryID: "cat-books", Price: 125000, UpdatedAt: replayT2},
	)
	produce(t, brokers, s.Kafka.ListingTopic,
		listingEventOfType(t, "L1", listingv1.ListingStatus_LISTING_STATUS_PUBLISHED, listingv1.ChangeType_CHANGE_TYPE_CREATED, replayT1),
		listingEventOfType(t, "L1", listingv1.ListingStatus_LISTING_STATUS_PUBLISHED, listingv1.ChangeType_CHANGE_TYPE_DELETED, replayT2),
	)

	require.NoError(t, runReplay(t, s))

	got := readRows(t, s.Warehouse.DuckDBPath)
	require.Len(t, got, 1)
	assert.Equal(t, "seller-L1", got["L1"].Seller)
	assert.True(t, got["L1"].Status.Valid)
	assert.Equal(t, "LISTING_STATUS_DELETED", got["L1"].Status.String)
	assert.True(t, replayT2.Equal(got["L1"].UpdatedAt))
}

func TestListingReplay_ExpiredDeleteEventLeavesRowUnchanged(t *testing.T) {
	brokers := testkit.Redpanda(t)
	s := baseSettings(t, brokers, nil)
	seedRows(t, s.Warehouse.DuckDBPath,
		&warehouse.ListingSellerRecord{ListingID: "L2", SellerID: "seller-L2", UpdatedAt: replayT2},
	)
	produce(t, brokers, s.Kafka.ListingTopic,
		listingEvent(t, "L1", listingv1.ListingStatus_LISTING_STATUS_PUBLISHED, replayT1),
	)

	require.NoError(t, runReplay(t, s))

	got := readRows(t, s.Warehouse.DuckDBPath)
	require.Len(t, got, 2)
	assert.Equal(t, "LISTING_STATUS_PUBLISHED", got["L1"].Status.String)
	assert.Equal(t, "seller-L2", got["L2"].Seller)
	assert.False(t, got["L2"].Status.Valid)
	assert.True(t, replayT2.Equal(got["L2"].UpdatedAt))
}

func produceCommittedTransaction(t *testing.T, brokers, topic string, recs ...*kgo.Record) {
	t.Helper()
	client, err := kgo.NewClient(kgo.SeedBrokers(brokers), kgo.AllowAutoTopicCreation(), kgo.TransactionalID("listing-replay-test"))
	require.NoError(t, err)
	defer client.Close()
	for _, r := range recs {
		r.Topic = topic
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	require.NoError(t, client.BeginTransaction())
	require.NoError(t, client.ProduceSync(ctx, recs...).FirstErr())
	require.NoError(t, client.EndTransaction(ctx, kgo.TryCommit))
}

func captureStdout(t *testing.T) func() string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "stdout")
	require.NoError(t, err)
	old := os.Stdout
	os.Stdout = f
	t.Cleanup(func() {
		os.Stdout = old
		_ = f.Close()
	})
	return func() string {
		b, err := os.ReadFile(f.Name())
		require.NoError(t, err)
		return string(b)
	}
}

func TestListingReplay_EndsBehindATransactionMarker(t *testing.T) {
	brokers := testkit.Redpanda(t)
	s := baseSettings(t, brokers, map[string]string{"LOG_LEVEL": "warn"})
	produceCommittedTransaction(t, brokers, s.Kafka.ListingTopic,
		listingEvent(t, "L1", listingv1.ListingStatus_LISTING_STATUS_PUBLISHED, replayT1),
		listingEvent(t, "L2", listingv1.ListingStatus_LISTING_STATUS_BANNED, replayT1),
	)
	logs := captureStdout(t)

	require.NoError(t, runReplay(t, s))

	got := readRows(t, s.Warehouse.DuckDBPath)
	require.Len(t, got, 2)
	assert.Equal(t, "LISTING_STATUS_PUBLISHED", got["L1"].Status.String)
	assert.Equal(t, "LISTING_STATUS_BANNED", got["L2"].Status.String)
	out := logs()
	require.Equal(t, 1, strings.Count(out, "\n"), out)
	var warn struct {
		Level      string
		Partition  *int32
		LastOffset *int64 `json:"last_offset"`
		EndOffset  *int64 `json:"end_offset"`
	}
	require.NoError(t, json.Unmarshal([]byte(out), &warn), out)
	assert.Equal(t, "WARN", warn.Level)
	require.True(t, warn.Partition != nil && warn.LastOffset != nil && warn.EndOffset != nil, out)
	assert.Equal(t, int32(0), *warn.Partition)
	assert.Equal(t, *warn.EndOffset-2, *warn.LastOffset, "only the marker is between the last record and the end")
}

func stockEvent(t *testing.T, eventID, listing string, stock int32, at time.Time) *kgo.Record {
	t.Helper()
	value := marshal(t, &eventsv1.EventEnvelope{
		EventId:    eventID,
		Type:       "platform.listing.v1.ListingStockChanged",
		Payload:    marshal(t, &listingv1.ListingStockChanged{ListingId: listing, Stock: stock}),
		OccurredAt: timestamppb.New(at),
	})
	return &kgo.Record{Key: []byte(listing), Value: value}
}

func readStock(t *testing.T, path string) map[string]int32 {
	t.Helper()
	w, err := duckdb.Open(context.Background(), path)
	require.NoError(t, err)
	defer w.Close()
	rows, err := w.DB().QueryContext(context.Background(), "SELECT event_id, stock FROM stock_facts")
	require.NoError(t, err)
	defer rows.Close()
	out := map[string]int32{}
	for rows.Next() {
		var id string
		var stock int32
		require.NoError(t, rows.Scan(&id, &stock))
		require.NotContains(t, out, id)
		out[id] = stock
	}
	require.NoError(t, rows.Err())
	return out
}

func TestListingReplay_FillsStockFactsOnce(t *testing.T) {
	brokers := testkit.Redpanda(t)
	s := baseSettings(t, brokers, map[string]string{"LOG_LEVEL": "warn"})
	stored, err := duckdb.Open(context.Background(), s.Warehouse.DuckDBPath)
	require.NoError(t, err)
	require.NoError(t, stored.WriteStockFacts(context.Background(), []*warehouse.StockFactRecord{
		{EventID: "s1/", ListingID: "L1", Stock: 5, OccurredAt: replayT1},
		{EventID: "s2/", ListingID: "L1", Stock: 4, OccurredAt: replayT2},
	}))
	require.NoError(t, stored.Close())
	produce(t, brokers, s.Kafka.ListingTopic,
		stockEvent(t, "s1", "L1", 5, replayT1),
		stockEvent(t, "s2", "L1", 4, replayT2),
		stockEvent(t, "s3", "L2", 9, replayT1),
		&kgo.Record{Key: []byte("bad"), Value: []byte{0xff, 0xff, 0xff, 0xff, 0x01}},
		stockEvent(t, "s4", "L2", 0, replayT2),
		stockEvent(t, "s5", "L3", 1, replayT1),
	)
	logs := captureStdout(t)
	want := map[string]int32{"s1/": 5, "s2/": 4, "s3/": 9, "s4/": 0, "s5/": 1}

	require.NoError(t, runReplay(t, s))
	assert.Equal(t, want, readStock(t, s.Warehouse.DuckDBPath))
	require.NoError(t, runReplay(t, s))
	assert.Equal(t, want, readStock(t, s.Warehouse.DuckDBPath))

	assert.Contains(t, logs(), "decode listing record failed")
}
