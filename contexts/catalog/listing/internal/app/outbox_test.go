package app_test

import (
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/app"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func insertPendingRow(t *testing.T, pool *pgxpool.Pool, id, aggregate string, createdAt time.Time) {
	t.Helper()
	if _, err := pool.Exec(t.Context(), `INSERT INTO outbox_events
		(event_id, aggregate_type, aggregate_id, event_type, payload, available_at, created_at)
		VALUES ($1, 'Listing', $2, 'platform.listing.v1.ListingChanged', $3, $4, $4)`,
		id, aggregate, []byte(id), createdAt); err != nil {
		t.Fatalf("insert %s: %v", id, err)
	}
}

func valuesByKey(recs []string, keys []string) map[string][]string {
	out := map[string][]string{}
	for i, v := range recs {
		out[keys[i]] = append(out[keys[i]], v)
	}
	return out
}

func TestPendingRowsArePublishedInSeqOrder(t *testing.T) {
	// scenario: Domain SDK: Pending rows are relayed in seq order
	url := migratedURL(t)
	pool := openPool(t, url)
	base := time.Date(2026, 9, 1, 8, 0, 0, 0, time.UTC)
	for i, r := range []struct{ id, agg string }{
		{"e1", "L1"}, {"e2", "L2"}, {"e3", "L1"}, {"e4", "L2"}, {"e5", "L1"},
	} {
		insertPendingRow(t, pool, r.id, r.agg, base.Add(time.Duration(i)*time.Minute))
	}

	brokers := testkit.Redpanda(t)
	r := start(t, domainSettings(testkit.FreePort(t), url, brokers))
	waitServing(t, r)

	recs := testkit.ReadAll(t, brokers, listingTopic, 5, 60*time.Second)
	values, keys := make([]string, len(recs)), make([]string, len(recs))
	for i, rec := range recs {
		values[i], keys[i] = string(rec.Value), string(rec.Key)
	}
	got := valuesByKey(values, keys)
	want := map[string][]string{"L1": {"e1", "e3", "e5"}, "L2": {"e2", "e4"}}
	for agg, ids := range want {
		if len(got[agg]) != len(ids) {
			t.Fatalf("records for %s = %v, want %v", agg, got[agg], ids)
		}
		for i := range ids {
			if got[agg][i] != ids[i] {
				t.Fatalf("records for %s = %v, want seq order %v", agg, got[agg], ids)
			}
		}
	}
	testkit.Eventually(t, 20*time.Second, func() bool {
		var n int
		err := pool.QueryRow(t.Context(), `SELECT count(*) FROM outbox_events WHERE status = 'published'`).Scan(&n)
		return err == nil && n == 5
	})
}

func TestRunPurgesPublishedOutboxRows(t *testing.T) {
	// scenario: Outbox purge: The service runs the purge on its schedule
	app.SetPurgeInterval(t, 200*time.Millisecond)
	url := migratedURL(t)
	pool := openPool(t, url)
	now := time.Now()
	ins := func(id, status string, age time.Duration) {
		t.Helper()
		at := now.Add(-age)
		if _, err := pool.Exec(t.Context(), `INSERT INTO outbox_events
			(event_id, aggregate_type, aggregate_id, event_type, payload, request_id, status, attempts, available_at, created_at, published_at)
			VALUES ($1, 'Listing', $1, 'platform.listing.v1.ListingChanged', $2, '', $3::text, 1, $4::timestamptz, $4::timestamptz, CASE WHEN $3::text = 'published' THEN $4::timestamptz END)`,
			id, []byte(id), status, at); err != nil {
			t.Fatalf("insert %s: %v", id, err)
		}
	}
	ins("pub-old", "published", 8*24*time.Hour)
	ins("pub-recent", "published", 6*24*time.Hour)
	ins("pending-old", "pending", 30*24*time.Hour)
	ins("failed-old", "failed", 30*24*time.Hour)

	r := start(t, domainSettings(testkit.FreePort(t), url, deadBroker))
	waitServing(t, r)

	count := func(id string) int {
		var n int
		if err := pool.QueryRow(t.Context(), `SELECT count(*) FROM outbox_events WHERE event_id = $1`, id).Scan(&n); err != nil {
			t.Fatalf("count %s: %v", id, err)
		}
		return n
	}
	testkit.Eventually(t, 5*time.Second, func() bool { return count("pub-old") == 0 })
	for _, id := range []string{"pub-recent", "pending-old", "failed-old"} {
		if count(id) != 1 {
			t.Errorf("row %s was purged; only published rows older than 7 days may be", id)
		}
	}
}
