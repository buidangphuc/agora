package export_test

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/export"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse/duckdb"
)

// fileExporter writes body to dst, or fails with err.
type fileExporter struct {
	body    string
	err     error
	calls   atomic.Int32
	seen    []string
	failRel string
}

func (f *fileExporter) ExportRelation(_ context.Context, rel, dst string) error {
	f.calls.Add(1)
	f.seen = append(f.seen, dst)
	if f.err != nil || f.failRel == rel {
		if f.err == nil {
			_ = os.WriteFile(dst, []byte("partial"), 0o600)
			return errors.New("fail " + rel)
		}
		_ = os.WriteFile(dst, []byte("partial"), 0o600)
		return f.err
	}
	return os.WriteFile(dst, []byte(f.body+rel), 0o600)
}

func TestOnce_ReplacesAtomicallyViaTempFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracking_events.parquet")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	reader, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	defer reader.Close()
	before, err := reader.Stat()
	if err != nil {
		t.Fatal(err)
	}
	e := &fileExporter{body: "new"}
	if err := export.Once(context.Background(), e, "r", path); err != nil {
		t.Fatalf("Once: %v", err)
	}
	if seen, _ := io.ReadAll(reader); string(seen) != "old" {
		t.Errorf("open reader saw %q, want the previous file untouched", seen)
	}
	if after, err := os.Stat(path); err != nil || os.SameFile(before, after) {
		t.Errorf("target was rewritten in place, want a new file (err=%v)", err)
	}
	if e.seen[0] != path+".tmp" {
		t.Errorf("exported to %q, want the temp file %q", e.seen[0], path+".tmp")
	}
	got, _ := os.ReadFile(path)
	if string(got) != "newr" {
		t.Errorf("target = %q, want newr", got)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("temp file left behind: %v", err)
	}
}

func TestOnce_FailureKeepsThePreviousFile(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracking_events.parquet")
	if err := os.WriteFile(path, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	e := &fileExporter{err: errors.New("disk full")}
	if err := export.Once(context.Background(), e, "r", path); err == nil {
		t.Fatal("want an error")
	}
	got, _ := os.ReadFile(path)
	if string(got) != "old" {
		t.Errorf("target = %q, want the previous export kept", got)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("partial temp file left behind: %v", err)
	}
}

func TestEnabled_OffByDefault(t *testing.T) {
	for _, c := range []struct {
		path     string
		interval int
		want     bool
	}{{"", 0, false}, {"/data/x.parquet", 0, false}, {"", 60, false}, {"/data/x.parquet", 60, true}} {
		if got := export.Enabled(c.path, c.interval); got != c.want {
			t.Errorf("Enabled(%q, %d) = %v, want %v", c.path, c.interval, got, c.want)
		}
	}
}

func TestRun_FailuresDoNotStopTheLoop(t *testing.T) {
	path := filepath.Join(t.TempDir(), "tracking_events.parquet")
	e := &fileExporter{err: errors.New("boom")}
	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		export.Run(ctx, e, path, 5*time.Millisecond, slog.New(slog.DiscardHandler))
		close(done)
	}()
	deadline := time.Now().Add(2 * time.Second)
	for e.calls.Load() < 3 && time.Now().Before(deadline) {
		time.Sleep(5 * time.Millisecond)
	}
	cancel()
	<-done
	if n := e.calls.Load(); n < 3 {
		t.Fatalf("export ran %d times; a failure must not stop the loop", n)
	}
}

func TestCycle_WritesEveryFileBesideTheTrackingFile(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tracking_events.parquet")
	e := &fileExporter{body: "x-"}
	if err := export.Cycle(context.Background(), e, path, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("Cycle: %v", err)
	}
	for _, name := range []string{"tracking_events", "tracking_events_resolved", "engagement_facts", "order_facts", "listing_sellers"} {
		got, err := os.ReadFile(filepath.Join(dir, name+".parquet"))
		if err != nil || string(got) != "x-"+name {
			t.Errorf("%s.parquet = %q, %v", name, got, err)
		}
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(left) != 0 {
		t.Errorf("temp files left behind: %v", left)
	}
}

func TestCycle_OneFailureDoesNotBlockTheOthers(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tracking_events.parquet")
	old := filepath.Join(dir, "engagement_facts.parquet")
	if err := os.WriteFile(old, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	e := &fileExporter{body: "x-", failRel: "engagement_facts"}
	if err := export.Cycle(context.Background(), e, path, slog.New(slog.DiscardHandler)); err == nil {
		t.Fatal("want the failure reported")
	}
	for _, name := range []string{"tracking_events", "tracking_events_resolved", "order_facts"} {
		if _, err := os.Stat(filepath.Join(dir, name+".parquet")); err != nil {
			t.Errorf("%s.parquet missing after a sibling failed: %v", name, err)
		}
	}
	if got, _ := os.ReadFile(old); string(got) != "old" {
		t.Errorf("failed file = %q, want the previous export kept", got)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(left) != 0 {
		t.Errorf("temp files left behind: %v", left)
	}
}

func openWriter(t *testing.T) *duckdb.Writer {
	t.Helper()
	w, err := duckdb.Open(context.Background(), filepath.Join(t.TempDir(), "wh.duckdb"))
	if err != nil {
		t.Fatalf("open duckdb: %v", err)
	}
	t.Cleanup(func() { _ = w.Close() })
	return w
}

// Scenario: Exported file has ecommerce columns
func TestExport_ExportedFileHasEcommerceColumns(t *testing.T) {
	ctx := context.Background()
	w := openWriter(t)
	rec := &warehouse.TrackingRecord{
		EventID: "e-1", EventType: "purchase", ListingID: "l-1", SessionID: "s-1",
		OccurredAt: time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC),
		Currency:   "VND", Value: 500000, TransactionID: "o-1",
		ItemListID: "home_feed", EventGroupID: "g-1", Position: 3,
	}
	if err := w.Write(ctx, []*warehouse.TrackingRecord{rec}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	path := filepath.Join(t.TempDir(), "tracking_events.parquet")
	if err := export.Once(ctx, w, warehouse.TableName, path); err != nil {
		t.Fatalf("Once: %v", err)
	}

	cols := []string{"item_list_id", "position", "event_group_id", "transaction_id", "currency", "value"}
	for _, c := range cols {
		var n int
		err := w.DB().QueryRowContext(ctx,
			"SELECT count(*) FROM parquet_schema('"+path+"') WHERE name = ?", c).Scan(&n)
		if err != nil || n != 1 {
			t.Errorf("parquet column %q present=%d err=%v", c, n, err)
		}
	}

	var listID, group, txn, cur string
	var pos, val int64
	err := w.DB().QueryRowContext(ctx,
		"SELECT item_list_id, position, event_group_id, transaction_id, currency, value FROM read_parquet('"+path+"') WHERE event_id = 'e-1'").
		Scan(&listID, &pos, &group, &txn, &cur, &val)
	if err != nil {
		t.Fatalf("read back parquet: %v", err)
	}
	if listID != "home_feed" || pos != 3 || group != "g-1" || txn != "o-1" || cur != "VND" || val != 500000 {
		t.Errorf("row = %q %d %q %q %q %d", listID, pos, group, txn, cur, val)
	}
}

// Scenario: Failed export keeps previous file
func TestExport_FailedExportKeepsPreviousFile(t *testing.T) {
	ctx := context.Background()
	w := openWriter(t)
	if err := w.Write(ctx, []*warehouse.TrackingRecord{{
		EventID: "e-1", EventType: "purchase", OccurredAt: time.Date(2026, 1, 2, 0, 0, 0, 0, time.UTC),
		TransactionID: "o-1", Currency: "VND", Value: 500000,
	}}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "tracking_events.parquet")
	if err := export.Once(ctx, w, warehouse.TableName, path); err != nil {
		t.Fatalf("first export: %v", err)
	}
	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}

	// The export query fails: the relation does not exist.
	if err := export.Once(ctx, w, "no_such_relation", path); err == nil {
		t.Fatal("want the export query to fail")
	}

	after, err := os.ReadFile(path)
	if err != nil || string(after) != string(before) {
		t.Errorf("previous parquet changed after failed export (err=%v)", err)
	}
	var n int
	if err := w.DB().QueryRowContext(ctx, "SELECT count(*) FROM read_parquet('"+path+"') WHERE transaction_id = 'o-1'").Scan(&n); err != nil || n != 1 {
		t.Errorf("previous file unreadable or changed: n=%d err=%v", n, err)
	}
	if _, err := os.Stat(path + ".tmp"); !os.IsNotExist(err) {
		t.Errorf("temp file left behind: %v", err)
	}
}

// Scenario: Import of a fixture day produces sessions (export half: the cycle ships the GA4 relations)
func TestCycle_ImportOfAFixtureDayProducesSessions_WritesGA4Files(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tracking_events.parquet")
	e := &fileExporter{body: "x-"}
	if err := export.Cycle(context.Background(), e, path, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("Cycle: %v", err)
	}
	for _, name := range []string{"ga4_sessions", "tracking_events_attributed"} {
		got, err := os.ReadFile(filepath.Join(dir, name+".parquet"))
		if err != nil || string(got) != "x-"+name {
			t.Errorf("%s.parquet = %q, %v (relation must be exported under its own name)", name, got, err)
		}
	}
}

// Scenario: Import of a fixture day produces sessions (a GA4 export failure keeps the previous file and blocks nothing)
func TestCycle_ImportOfAFixtureDayProducesSessions_GA4FailureIsIsolated(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "tracking_events.parquet")
	old := filepath.Join(dir, "ga4_sessions.parquet")
	if err := os.WriteFile(old, []byte("old"), 0o600); err != nil {
		t.Fatal(err)
	}
	e := &fileExporter{body: "x-", failRel: "ga4_sessions"}
	if err := export.Cycle(context.Background(), e, path, slog.New(slog.DiscardHandler)); err == nil {
		t.Fatal("want the failure reported")
	}
	if got, _ := os.ReadFile(old); string(got) != "old" {
		t.Errorf("ga4_sessions.parquet = %q, want the previous export kept", got)
	}
	for _, name := range []string{"tracking_events", "tracking_events_attributed"} {
		if _, err := os.Stat(filepath.Join(dir, name+".parquet")); err != nil {
			t.Errorf("%s.parquet missing after ga4_sessions failed: %v", name, err)
		}
	}
}

// Scenario: Import of a fixture day produces sessions (real DuckDB: exported sessions and attributed view carry the data)
func TestExport_ImportOfAFixtureDayProducesSessions_RealRelations(t *testing.T) {
	ctx := context.Background()
	w := openWriter(t)
	if _, err := w.DB().ExecContext(ctx, `INSERT INTO ga4_sessions (export_date, user_pseudo_id, session_id, source, medium, campaign, landing_page, ts, ended_at) VALUES
	 (DATE '2026-10-01', '111.222', 's1', 'google', 'cpc', 'spring', 'https://agora.test/p/1', TIMESTAMP '2026-10-01 10:00:00', TIMESTAMP '2026-10-01 10:15:00'),
	 (DATE '2026-10-01', '111.222', 's2', 'direct', '(none)', '', 'https://agora.test/', TIMESTAMP '2026-10-01 12:00:00', TIMESTAMP '2026-10-01 12:05:00'),
	 (DATE '2026-10-01', '333.444', 's3', 'bing', 'organic', '', 'https://agora.test/p/2', TIMESTAMP '2026-10-01 09:00:00', TIMESTAMP '2026-10-01 09:10:00')`); err != nil {
		t.Fatalf("seed ga4_sessions: %v", err)
	}
	if err := w.Write(ctx, []*warehouse.TrackingRecord{{
		EventID: "e-1", EventType: "view", ListingID: "l-1", SessionID: "x",
		OccurredAt: time.Date(2026, 10, 1, 10, 5, 0, 0, time.UTC), GaClientID: "111.222",
	}}); err != nil {
		t.Fatalf("Write: %v", err)
	}

	dir := t.TempDir()
	sessions := filepath.Join(dir, "ga4_sessions.parquet")
	attributed := filepath.Join(dir, "tracking_events_attributed.parquet")
	if err := export.Once(ctx, w, "ga4_sessions", sessions); err != nil {
		t.Fatalf("export ga4_sessions: %v", err)
	}
	if err := export.Once(ctx, w, "tracking_events_attributed", attributed); err != nil {
		t.Fatalf("export tracking_events_attributed: %v", err)
	}

	var n, nonEmpty int
	if err := w.DB().QueryRowContext(ctx, "SELECT count(*), count(*) FILTER (WHERE source <> '' AND medium <> '' AND session_id <> '') FROM read_parquet('"+sessions+"') WHERE export_date = DATE '2026-10-01'").Scan(&n, &nonEmpty); err != nil {
		t.Fatalf("read sessions parquet: %v", err)
	}
	if n != 3 || nonEmpty != 3 {
		t.Errorf("sessions parquet rows=%d with source/medium/session_id=%d, want 3 and 3", n, nonEmpty)
	}
	for _, c := range []string{"export_date", "ended_at", "user_pseudo_id", "landing_page"} {
		var k int
		if err := w.DB().QueryRowContext(ctx, "SELECT count(*) FROM parquet_schema('"+sessions+"') WHERE name = ?", c).Scan(&k); err != nil || k != 1 {
			t.Errorf("ga4_sessions parquet column %q present=%d err=%v", c, k, err)
		}
	}

	var src, med string
	var rows int
	if err := w.DB().QueryRowContext(ctx, "SELECT count(*) OVER (), source, medium FROM read_parquet('"+attributed+"') WHERE event_id = 'e-1'").Scan(&rows, &src, &med); err != nil {
		t.Fatalf("read attributed parquet: %v", err)
	}
	if rows != 1 || src != "google" || med != "cpc" {
		t.Errorf("attributed rows=%d source=%q medium=%q, want 1 google cpc", rows, src, med)
	}
}

const sessionSeed = `INSERT INTO ga4_sessions (export_date, user_pseudo_id, session_id, source, medium, campaign, landing_page, ts, ended_at) VALUES
 (DATE '2026-10-01', '111.222', 's1', 'google', 'cpc', 'spring', 'https://agora.test/p/1', TIMESTAMP '2026-10-01 10:00:00', TIMESTAMP '2026-10-01 10:15:00')`

var contextCols = []string{"consent_personalization", "consent_version", "item_list_id", "position", "session_source", "session_medium", "session_campaign"}

func parquetHasCols(t *testing.T, w *duckdb.Writer, path string, cols []string) {
	t.Helper()
	for _, c := range cols {
		var n int
		err := w.DB().QueryRowContext(context.Background(),
			"SELECT count(*) FROM parquet_schema('"+path+"') WHERE name = ?", c).Scan(&n)
		if err != nil || n != 1 {
			t.Errorf("parquet column %q present=%d err=%v", c, n, err)
		}
	}
}

// Scenario: Exported file has consent and context columns
func TestExport_ExportedFileHasConsentAndContextColumns(t *testing.T) {
	ctx := context.Background()
	w := openWriter(t)
	if _, err := w.DB().ExecContext(ctx, sessionSeed); err != nil {
		t.Fatalf("seed ga4_sessions: %v", err)
	}
	if err := w.Write(ctx, []*warehouse.TrackingRecord{{
		EventID: "e-1", EventType: "view", ListingID: "l-1", SessionID: "x",
		OccurredAt: time.Date(2026, 10, 1, 10, 5, 0, 0, time.UTC), GaClientID: "111.222",
		ConsentPersonalization: true, ConsentVersion: 2, ItemListID: "home_feed", Position: 4,
	}}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	path := filepath.Join(t.TempDir(), "tracking_events.parquet")
	if err := export.Once(ctx, w, warehouse.TableName, path); err != nil {
		t.Fatalf("Once: %v", err)
	}
	parquetHasCols(t, w, path, contextCols)

	var cp bool
	var cv, pos int64
	var list, src, med, camp string
	if err := w.DB().QueryRowContext(ctx, "SELECT consent_personalization, consent_version, item_list_id, position, session_source, session_medium, session_campaign FROM read_parquet('"+path+"') WHERE event_id = 'e-1'").
		Scan(&cp, &cv, &list, &pos, &src, &med, &camp); err != nil {
		t.Fatalf("read back parquet: %v", err)
	}
	if !cp || cv != 2 || list != "home_feed" || pos != 4 || src != "google" || med != "cpc" || camp != "spring" {
		t.Errorf("row = %v %d %q %d %q %q %q", cp, cv, list, pos, src, med, camp)
	}
}

// Scenario: Unmatched event has empty session context
func TestExport_UnmatchedEventHasEmptySessionContext(t *testing.T) {
	ctx := context.Background()
	w := openWriter(t)
	if _, err := w.DB().ExecContext(ctx, sessionSeed); err != nil {
		t.Fatalf("seed ga4_sessions: %v", err)
	}
	at := time.Date(2026, 10, 1, 10, 5, 0, 0, time.UTC)
	if err := w.Write(ctx, []*warehouse.TrackingRecord{
		{EventID: "e-empty", EventType: "view", ListingID: "l-1", SessionID: "x", OccurredAt: at, GaClientID: ""},
		{EventID: "e-nomatch", EventType: "view", ListingID: "l-2", SessionID: "y", OccurredAt: at, GaClientID: "999.000"},
	}); err != nil {
		t.Fatalf("Write: %v", err)
	}
	path := filepath.Join(t.TempDir(), "tracking_events.parquet")
	if err := export.Once(ctx, w, warehouse.TableName, path); err != nil {
		t.Fatalf("Once: %v", err)
	}
	parquetHasCols(t, w, path, []string{"session_source", "session_medium", "session_campaign"})

	var rows, empty int
	if err := w.DB().QueryRowContext(ctx, "SELECT count(*), count(*) FILTER (WHERE session_source = '' AND session_medium = '' AND session_campaign = '') FROM read_parquet('"+path+"')").
		Scan(&rows, &empty); err != nil {
		t.Fatalf("read back parquet: %v", err)
	}
	if rows != 2 || empty != 2 {
		t.Errorf("rows=%d with empty session context=%d, want 2 and 2", rows, empty)
	}
}

// Scenario: Export never reads GA4 as an interaction source
func TestExport_NeverReadsGA4AsInteractionSource(t *testing.T) {
	ctx := context.Background()
	w := openWriter(t)
	if _, err := w.DB().ExecContext(ctx, sessionSeed); err != nil {
		t.Fatalf("seed ga4_sessions: %v", err)
	}
	path := filepath.Join(t.TempDir(), "tracking_events.parquet")
	if err := export.Once(ctx, w, warehouse.TableName, path); err != nil {
		t.Fatalf("Once: %v", err)
	}
	parquetHasCols(t, w, path, contextCols)
	var n int
	if err := w.DB().QueryRowContext(ctx, "SELECT count(*) FROM read_parquet('"+path+"')").Scan(&n); err != nil || n != 0 {
		t.Errorf("exported rows = %d (err=%v), want 0 when only ga4_sessions rows exist", n, err)
	}
}

func TestListingSellersParquetHasStatusColumn(t *testing.T) {
	ctx := context.Background()
	w := openWriter(t)
	at := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	if err := w.UpsertListingSellers(ctx, []*warehouse.ListingSellerRecord{
		{ListingID: "L1", SellerID: "s1", CategoryID: "cat", Price: 100, Status: "LISTING_STATUS_PUBLISHED", UpdatedAt: at},
		{ListingID: "L2", SellerID: "s2", CategoryID: "cat", Price: 200, UpdatedAt: at},
	}); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "listing_sellers.parquet")
	if err := export.Once(ctx, w, warehouse.ListingSellersTableName, path); err != nil {
		t.Fatalf("Once: %v", err)
	}
	rows, err := w.DB().QueryContext(ctx, "SELECT name FROM parquet_schema('"+path+"') WHERE name <> 'duckdb_schema'")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var cols []string
	for rows.Next() {
		var n string
		if err := rows.Scan(&n); err != nil {
			t.Fatal(err)
		}
		cols = append(cols, n)
	}
	want := []string{"listing_id", "seller_id", "updated_at", "category_id", "price", "status"}
	if len(cols) != len(want) {
		t.Fatalf("columns = %v, want %v", cols, want)
	}
	for i := range want {
		if cols[i] != want[i] {
			t.Fatalf("columns = %v, want %v", cols, want)
		}
	}
	var s1 string
	var n2 int
	if err := w.DB().QueryRowContext(ctx, "SELECT status FROM read_parquet('"+path+"') WHERE listing_id = 'L1'").Scan(&s1); err != nil || s1 != "LISTING_STATUS_PUBLISHED" {
		t.Errorf("L1 status = %q, err = %v", s1, err)
	}
	if err := w.DB().QueryRowContext(ctx, "SELECT count(*) FROM read_parquet('"+path+"') WHERE listing_id = 'L2' AND status IS NULL").Scan(&n2); err != nil || n2 != 1 {
		t.Errorf("L2 status null rows = %d, err = %v", n2, err)
	}

	if err := w.UpsertListingSellers(ctx, []*warehouse.ListingSellerRecord{
		{ListingID: "L1", SellerID: "s1", CategoryID: "cat", Price: 150, Status: "LISTING_STATUS_BANNED", UpdatedAt: at.Add(time.Minute)},
	}); err != nil {
		t.Fatal(err)
	}
	if err := export.Once(ctx, w, warehouse.ListingSellersTableName, path); err != nil {
		t.Fatalf("second Once: %v", err)
	}
	var rowsL1, price int
	var status string
	if err := w.DB().QueryRowContext(ctx, "SELECT count(*), max(price), max(status) FROM read_parquet('"+path+"') WHERE listing_id = 'L1'").Scan(&rowsL1, &price, &status); err != nil {
		t.Fatal(err)
	}
	if rowsL1 != 1 || price != 150 || status != "LISTING_STATUS_BANNED" {
		t.Errorf("edited L1 = %d rows, price %d, status %q; want one row at 150, LISTING_STATUS_BANNED", rowsL1, price, status)
	}
}

type failingRelationExporter struct {
	*duckdb.Writer
	failRel string
}

func (f failingRelationExporter) ExportRelation(ctx context.Context, rel, dst string) error {
	if rel == f.failRel {
		_ = os.WriteFile(dst, []byte("partial"), 0o600)
		return errors.New("export failed: " + rel)
	}
	return f.Writer.ExportRelation(ctx, rel, dst)
}

func parquetMentions(t *testing.T, w *duckdb.Writer, path, needle string) int {
	t.Helper()
	var n int
	q := "SELECT count(*) FROM read_parquet('" + path + "') t WHERE to_json(t)::VARCHAR LIKE '%' || ? || '%'"
	if err := w.DB().QueryRowContext(context.Background(), q, needle).Scan(&n); err != nil {
		t.Fatalf("scan %s: %v", path, err)
	}
	return n
}

func eraseFixture(t *testing.T) *duckdb.Writer {
	t.Helper()
	ctx := context.Background()
	w, err := duckdb.Open(ctx, "", duckdb.WithTombstoneSecret("export-secret"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = w.Close() })
	at := time.Date(2026, 10, 1, 9, 0, 0, 0, time.UTC)
	must := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	must(w.Write(ctx, []*warehouse.TrackingRecord{
		{EventID: "t1", EventType: "view", ListingID: "l1", SessionID: "sess-erase-14", AnonymousID: "anon-erase-A1", OccurredAt: at, PrincipalID: "user-erase-14", PrincipalType: "user"},
		{EventID: "t2", EventType: "view", ListingID: "l1", SessionID: "sess-pre", AnonymousID: "anon-erase-A1", OccurredAt: at},
	}))
	must(w.WriteOrderFacts(ctx, []*warehouse.OrderFactRecord{
		{EventID: "o1", OrderID: "ord", ListingID: "l1", SellerID: "s", Quantity: 1, UnitPrice: 5, Currency: "VND", OccurredAt: at, Status: "PAID", BuyerID: "user-erase-14"},
	}))
	must(w.WriteEngagementFacts(ctx, []*warehouse.EngagementFactRecord{
		{EventID: "e1", Fact: warehouse.FactFavoriteAdded, UserID: "user-erase-14", ListingID: "l1", OccurredAt: at},
		{EventID: "e2", Fact: warehouse.FactReviewCreated, UserID: "user-erase-14", ListingID: "l1", SellerID: "s", Rating: 5, ReviewID: "r1", OccurredAt: at},
	}))
	return w
}

// Scenario: AUE-14 Exported files are clean after one cycle
func TestExportErasedUserAbsentFromAllSevenFilesAfterOneCycle(t *testing.T) {
	ctx := context.Background()
	w := eraseFixture(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "tracking_events.parquet")
	if err := export.Cycle(ctx, w, path, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("first cycle: %v", err)
	}
	if parquetMentions(t, w, path, "user-erase-14") == 0 {
		t.Fatal("fixture: the pre-purge export should contain the user")
	}

	if _, err := w.EraseUser(ctx, "user-erase-14"); err != nil {
		t.Fatalf("EraseUser: %v", err)
	}
	if err := export.Cycle(ctx, w, path, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("cycle after purge: %v", err)
	}

	targets := export.Targets(path)
	if len(targets) != 7 {
		t.Fatalf("export targets = %d, want 7", len(targets))
	}
	for _, tg := range targets {
		for _, needle := range []string{"user-erase-14", "anon-erase-A1", "sess-erase-14"} {
			if n := parquetMentions(t, w, tg.Path, needle); n != 0 {
				t.Errorf("%s still carries %q in %d rows", filepath.Base(tg.Path), needle, n)
			}
		}
	}
}

// Scenario: AUE-39 A failed export keeps the previous clean file and never exposes a partial one
func TestExportFailedFileKeepsPreviousCleanFile(t *testing.T) {
	ctx := context.Background()
	w := eraseFixture(t)
	dir := t.TempDir()
	path := filepath.Join(dir, "tracking_events.parquet")
	failed := filepath.Join(dir, "engagement_facts.parquet")
	if err := os.WriteFile(failed, []byte("previous-clean"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := w.EraseUser(ctx, "user-erase-14"); err != nil {
		t.Fatalf("EraseUser: %v", err)
	}
	var logs strings.Builder
	logger := slog.New(slog.NewTextHandler(&logs, nil))

	err := export.Cycle(ctx, failingRelationExporter{Writer: w, failRel: warehouse.EngagementFactsTableName}, path, logger)

	if err == nil {
		t.Fatal("the failed file must be reported")
	}
	if !strings.Contains(logs.String(), warehouse.EngagementFactsTableName) {
		t.Errorf("the failed file is not named in the logs: %s", logs.String())
	}
	if got, _ := os.ReadFile(failed); string(got) != "previous-clean" {
		t.Errorf("failed file = %q, want the previous file kept untouched", got)
	}
	if left, _ := filepath.Glob(filepath.Join(dir, "*.tmp")); len(left) != 0 {
		t.Errorf("partial temp files left behind: %v", left)
	}
	for _, tg := range export.Targets(path) {
		if tg.Relation == warehouse.EngagementFactsTableName {
			continue
		}
		if n := parquetMentions(t, w, tg.Path, "user-erase-14"); n != 0 {
			t.Errorf("%s carries the erased id in %d rows", filepath.Base(tg.Path), n)
		}
	}

	if err := export.Cycle(ctx, w, path, slog.New(slog.DiscardHandler)); err != nil {
		t.Fatalf("next cycle: %v", err)
	}
	if n := parquetMentions(t, w, failed, "user-erase-14"); n != 0 {
		t.Errorf("replaced file still carries the erased id in %d rows", n)
	}
}
