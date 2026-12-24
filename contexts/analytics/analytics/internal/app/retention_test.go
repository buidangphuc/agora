package app_test

import (
	"context"
	"database/sql"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/app"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
)

func countIn(t *testing.T, db *sql.DB, q string) int {
	t.Helper()
	var n int
	if err := db.QueryRow(q).Scan(&n); err != nil {
		return -1
	}
	return n
}

func TestConsumerDeletesOldTrackingDataAtStart(t *testing.T) {
	ctx := context.Background()
	parquet := filepath.Join(t.TempDir(), "tracking_events.parquet")
	s := baseSettings(t, closedBroker(t), map[string]string{
		"PARQUET_EXPORT_PATH":             parquet,
		"PARQUET_EXPORT_INTERVAL_SECONDS": "1",
	})
	old := time.Now().UTC().AddDate(0, -14, 0)
	w, err := duckdb.Open(ctx, s.Warehouse.DuckDBPath)
	require.NoError(t, err)
	require.NoError(t, w.Write(ctx, []*warehouse.TrackingRecord{
		{EventID: "old", EventType: "view", OccurredAt: old},
		{EventID: "new", EventType: "view", OccurredAt: time.Now().UTC()},
	}))
	_, err = w.DB().Exec("INSERT INTO ga4_sessions (user_pseudo_id, session_id, ts, ended_at) VALUES ('p', 's', ?, ?)", old, old)
	require.NoError(t, err)
	require.NoError(t, w.Close())

	p := startProc(t, app.RunConsumer, s)
	reader, err := sql.Open("duckdb", "")
	require.NoError(t, err)
	t.Cleanup(func() { _ = reader.Close() })
	testkit.Eventually(t, 20*time.Second, func() bool {
		return countIn(t, reader, "SELECT count(*) FROM read_parquet('"+parquet+"')") == 1
	})
	p.stopAndWait(t)

	w, err = duckdb.Open(ctx, s.Warehouse.DuckDBPath)
	require.NoError(t, err)
	t.Cleanup(func() { _ = w.Close() })
	assert.Equal(t, 1, countIn(t, w.DB(), "SELECT count(*) FROM tracking_events"))
	assert.Equal(t, 1, countIn(t, w.DB(), "SELECT count(*) FROM tracking_events WHERE event_id = 'new'"))
	assert.Zero(t, countIn(t, w.DB(), "SELECT count(*) FROM ga4_sessions"))
}

func TestRetentionCutoffStaysInTheTargetMonth(t *testing.T) {
	at := func(year int, month time.Month, day int) time.Time {
		return time.Date(year, month, day, 3, 4, 5, 6, time.UTC)
	}
	for name, tc := range map[string]struct {
		now    time.Time
		months int
		want   time.Time
	}{
		"31 March to a 28 day February": {at(2027, time.March, 31), 13, at(2026, time.February, 28)},
		"31 March to a leap February":   {at(2025, time.March, 31), 13, at(2024, time.February, 29)},
		"29 March to a 28 day February": {at(2027, time.March, 29), 13, at(2026, time.February, 28)},
		"29 March to a leap February":   {at(2025, time.March, 29), 13, at(2024, time.February, 29)},
		"31 May to a 30 day April":      {at(2027, time.May, 31), 13, at(2026, time.April, 30)},
		"31 January to December":        {at(2027, time.January, 31), 13, at(2025, time.December, 31)},
		"a day that exists":             {at(2026, time.December, 24), 13, at(2025, time.November, 24)},
	} {
		t.Run(name, func(t *testing.T) {
			assert.Equal(t, tc.want, app.RetentionCutoff(tc.now, tc.months))
		})
	}
}
