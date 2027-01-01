package duckdb

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
)

var errDDL = errors.New("ddl refused")

type ddlRecorder struct {
	statements []string
	failAt     int
}

func (r *ddlRecorder) Connect(context.Context) (driver.Conn, error) { return r, nil }
func (r *ddlRecorder) Driver() driver.Driver                        { return nil }
func (r *ddlRecorder) Prepare(string) (driver.Stmt, error)          { return nil, driver.ErrSkip }
func (r *ddlRecorder) Begin() (driver.Tx, error)                    { return nil, driver.ErrSkip }
func (r *ddlRecorder) Close() error                                 { return nil }

func (r *ddlRecorder) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	r.statements = append(r.statements, strings.Join(strings.Fields(query), " "))
	if len(r.statements) == r.failAt {
		return nil, errDDL
	}
	return driver.RowsAffected(0), nil
}

func recordSchema(t *testing.T, failAt int) ([]string, error) {
	t.Helper()
	rec := &ddlRecorder{failAt: failAt}
	db := sql.OpenDB(rec)
	defer db.Close()
	err := (&Writer{db: db}).ensureSchema(context.Background())
	return rec.statements, err
}

type wantStatement struct{ prefix, failure string }

func wantTable(table, migrate string, columns ...string) []wantStatement {
	want := []wantStatement{{"CREATE TABLE IF NOT EXISTS " + table + " (", "ensure " + table + " table"}}
	for _, c := range columns {
		want = append(want, wantStatement{
			"ALTER TABLE " + table + " ADD COLUMN IF NOT EXISTS " + c,
			migrate + " " + strings.Fields(c)[0],
		})
	}
	return want
}

func schemaColumns(schema []warehouse.Column) []string {
	columns := make([]string, len(schema))
	for i, c := range schema {
		columns[i] = c.Name + " " + c.DuckDBType
	}
	return columns
}

func wantSchema() []wantStatement {
	var want []wantStatement
	want = append(want, wantTable("tracking_events", "migrate column", schemaColumns(warehouse.Schema)...)...)
	want = append(want, wantTable("order_facts", "migrate order_facts column", schemaColumns(warehouse.OrderFactsSchema)...)...)
	want = append(want, wantTable("ga4_sessions", "migrate ga4_sessions column", schemaColumns(warehouse.GA4SessionsSchema)...)...)
	want = append(want, wantTable("ga4_events_daily", "migrate ga4_events_daily column", schemaColumns(warehouse.GA4EventsDailySchema)...)...)
	want = append(want, wantTable("ga4_import_runs", "migrate ga4_import_runs column", schemaColumns(warehouse.GA4ImportRunsSchema)...)...)
	want = append(want, wantTable("erased_users", "")...)
	want = append(want, wantTable("listing_sellers", "migrate listing_sellers column", "category_id VARCHAR", "price BIGINT", "status VARCHAR")...)
	want = append(want, wantTable("stock_facts", "migrate stock_facts column", schemaColumns(warehouse.StockFactsSchema)...)...)
	want = append(want, wantTable("tracking_ingest_counters", "")...)
	return append(want,
		wantStatement{"CREATE TABLE IF NOT EXISTS engagement_facts (", "ensure engagement facts schema"},
		wantStatement{"ALTER TABLE engagement_facts ADD COLUMN IF NOT EXISTS review_id VARCHAR", "ensure engagement facts schema"},
		wantStatement{"CREATE OR REPLACE VIEW favorites_current AS", "ensure engagement facts schema"},
		wantStatement{"CREATE OR REPLACE VIEW follows_current AS", "ensure engagement facts schema"},
		wantStatement{"CREATE OR REPLACE VIEW order_facts_net AS", "ensure order_facts_net view"},
		wantStatement{"CREATE OR REPLACE VIEW stock_current AS", "ensure stock_current view"},
		wantStatement{"CREATE OR REPLACE VIEW stock_spells AS", "ensure stock_spells view"},
		wantStatement{"CREATE OR REPLACE VIEW ga4_events AS", "ensure ga4_events view"},
		wantStatement{"CREATE OR REPLACE VIEW tracking_identity AS", "ensure stitching view"},
		wantStatement{"CREATE OR REPLACE VIEW tracking_events_resolved AS", "ensure stitching view"},
		wantStatement{"CREATE OR REPLACE VIEW tracking_events_attributed AS", "ensure attributed view"},
	)
}

func TestEnsureSchema_RunsTablesThenMigrationsThenViews(t *testing.T) {
	got, err := recordSchema(t, 0)
	if err != nil {
		t.Fatal(err)
	}
	want := wantSchema()
	if len(got) != len(want) {
		t.Fatalf("ran %d statements, want %d:\n%s", len(got), len(want), strings.Join(got, "\n"))
	}
	for i, w := range want {
		if !strings.HasPrefix(got[i], w.prefix) {
			t.Errorf("statement %d = %q, want prefix %q", i+1, got[i], w.prefix)
		}
	}
}

func TestEnsureSchema_StopsAtTheFailingStatementAndNamesIt(t *testing.T) {
	for i, w := range wantSchema() {
		t.Run(fmt.Sprintf("%d %s", i+1, w.failure), func(t *testing.T) {
			ran, err := recordSchema(t, i+1)
			if !errors.Is(err, errDDL) {
				t.Fatalf("error = %v, want it to wrap the driver error", err)
			}
			if want := w.failure + ": " + errDDL.Error(); err.Error() != want {
				t.Errorf("error = %q, want %q", err, want)
			}
			if len(ran) != i+1 {
				t.Errorf("ran %d statements, want to stop after %d", len(ran), i+1)
			}
		})
	}
}
