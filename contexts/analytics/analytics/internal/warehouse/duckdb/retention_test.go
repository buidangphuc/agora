package duckdb

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/export"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
)

var (
	retNow    = time.Date(2026, 12, 24, 10, 0, 0, 0, time.UTC)
	retBefore = retNow.AddDate(0, -13, 0)
	retOld    = retNow.AddDate(0, -13, -1)
	retKept   = retNow.AddDate(0, -12, 0)
)

func retTrack(id string, at time.Time) *warehouse.TrackingRecord {
	r := erTrack(id, "user-"+id, "s-"+id, "anon-"+id, "")
	r.OccurredAt = at
	return r
}

func retStrings(t *testing.T, w *Writer, q string) []string {
	t.Helper()
	rows, err := w.DB().Query(q)
	require.NoError(t, err)
	defer rows.Close()
	out := []string{}
	for rows.Next() {
		var s string
		require.NoError(t, rows.Scan(&s))
		out = append(out, s)
	}
	require.NoError(t, rows.Err())
	return out
}

func TestPurgeTrackingDeletesOldEventsFromTableAndExport(t *testing.T) {
	ctx := context.Background()
	w := erOpen(t, erSecret)
	erWrite(t, w, retTrack("old", retOld), retTrack("edge", retBefore), retTrack("kept", retKept))

	events, sessions, err := w.PurgeTracking(ctx, retBefore)

	require.NoError(t, err)
	assert.EqualValues(t, 1, events)
	assert.Zero(t, sessions)
	assert.Equal(t, []string{"edge", "kept"}, retStrings(t, w, "SELECT event_id FROM tracking_events ORDER BY event_id"))

	path := filepath.Join(t.TempDir(), "tracking_events.parquet")
	require.NoError(t, export.Once(ctx, w, warehouse.TableName, path))
	assert.Equal(t, []string{"edge", "kept"}, retStrings(t, w, "SELECT event_id FROM read_parquet('"+path+"') ORDER BY event_id"))

	events, _, err = w.PurgeTracking(ctx, retBefore)
	require.NoError(t, err)
	assert.Zero(t, events)
}

func TestPurgeTrackingKeepsBusinessFacts(t *testing.T) {
	ctx := context.Background()
	w := erOpen(t, erSecret)
	old := retNow.AddDate(0, -14, 0)
	require.NoError(t, w.WriteOrderFacts(ctx, []*warehouse.OrderFactRecord{
		{EventID: "o", OrderID: "ord", ListingID: "l", SellerID: "s", Quantity: 1, UnitPrice: 10, Currency: "VND", OccurredAt: old, Status: "PAID", BuyerID: "b"},
	}))
	require.NoError(t, w.WriteEngagementFacts(ctx, []*warehouse.EngagementFactRecord{
		{EventID: "e", Fact: warehouse.FactFavoriteAdded, UserID: "b", ListingID: "l", OccurredAt: old},
	}))

	_, _, err := w.PurgeTracking(ctx, retBefore)

	require.NoError(t, err)
	assert.Equal(t, []string{"o"}, retStrings(t, w, "SELECT event_id FROM order_facts"))
	assert.Equal(t, []string{"e"}, retStrings(t, w, "SELECT event_id FROM engagement_facts"))
}

func retSession(t *testing.T, w *Writer, id string, at time.Time) {
	t.Helper()
	exec := func(q string, args ...any) {
		_, err := w.DB().Exec(q, args...)
		require.NoError(t, err)
	}
	exec("INSERT INTO ga4_sessions (user_pseudo_id, session_id, ts, ended_at) VALUES (?, ?, ?, ?)", "p-"+id, id, at, at.Add(time.Hour))
	exec("INSERT INTO ga4_events_daily (day, event_name, events) VALUES (?, 'page_view', 1)", at)
	exec("INSERT INTO ga4_import_runs (export_date, rows, finished_at) VALUES (?, 1, ?)", at, at)
}

func TestPurgeTrackingDeletesOldGA4Sessions(t *testing.T) {
	w := erOpen(t, erSecret)
	retSession(t, w, "old", retOld)
	retSession(t, w, "kept", retKept)

	events, sessions, err := w.PurgeTracking(context.Background(), retBefore)

	require.NoError(t, err)
	assert.Zero(t, events)
	assert.EqualValues(t, 1, sessions)
	assert.Equal(t, []string{"kept"}, retStrings(t, w, "SELECT session_id FROM ga4_sessions"))
	assert.Len(t, retStrings(t, w, "SELECT event_name FROM ga4_events_daily"), 2)
	assert.Len(t, retStrings(t, w, "SELECT CAST(export_date AS VARCHAR) FROM ga4_import_runs"), 2)
}

func TestPurgeTrackingRollsBackAsAWhole(t *testing.T) {
	ctx := context.Background()
	w := erOpen(t, erSecret)
	erWrite(t, w, retTrack("old", retOld))
	_, err := w.DB().ExecContext(ctx, "DROP TABLE ga4_sessions")
	require.NoError(t, err)

	_, _, err = w.PurgeTracking(ctx, retBefore)

	require.Error(t, err)
	assert.Equal(t, []string{"old"}, retStrings(t, w, "SELECT event_id FROM tracking_events"))
}

func TestPurgeTrackingKeepsSessionsWhenEventsFail(t *testing.T) {
	ctx := context.Background()
	w := erOpen(t, erSecret)
	retSession(t, w, "old", retOld)
	_, err := w.DB().ExecContext(ctx, "ALTER TABLE tracking_events RENAME TO tracking_events_gone")
	require.NoError(t, err)

	_, _, err = w.PurgeTracking(ctx, retBefore)

	require.Error(t, err)
	assert.Equal(t, []string{"old"}, retStrings(t, w, "SELECT session_id FROM ga4_sessions"))
}
