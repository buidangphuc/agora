// Package duckdb is the local/test WarehouseWriter adapter. It appends
// TrackingRecords into an embedded DuckDB database (columnar storage, analyst-
// queryable, no external service) and can export the table to columnar Parquet.
// It owns its own DDL, derived from warehouse.Schema so it can never drift from
// the BigQuery adapter.
package duckdb

import (
	"context"
	"database/sql"
	"fmt"
	"strings"
	"time"

	// Registers the "duckdb" database/sql driver. Requires CGO at build time;
	// the worker image builds it in Docker/CI (Go is not on the host).
	_ "github.com/marcboeker/go-duckdb"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
)

// Writer appends TrackingRecords to a DuckDB `tracking_events` table.
type Writer struct {
	db   *sql.DB
	path string
	now  func() time.Time // ingested_at clock; overridable in tests

	tombstoneSecret string
}

// Open dials (opens/creates) the DuckDB file at path and ensures the schema.
func Open(ctx context.Context, path string, opts ...Option) (*Writer, error) {
	db, err := sql.Open("duckdb", path)
	if err != nil {
		return nil, fmt.Errorf("open duckdb %q: %w", path, err)
	}
	w := &Writer{db: db, path: path, now: time.Now}
	for _, o := range opts {
		o(w)
	}
	if err := w.ensureSchema(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	return w, nil
}

// insertSQL is the parameterized append for one row, column order == Schema.
var (
	insertSQL           = buildInsertSQL()
	insertOrderFactsSQL = buildInsertOrderFactsSQL()
)

// buildIdempotentInsert builds an anti-join append keyed on event_id:
// INSERT ... SELECT CAST(? AS type)... WHERE NOT EXISTS (same event_id). Kafka
// delivery is at-least-once, so a redelivered event must not create a second
// row. An anti-join (not a unique index) is used because existing volumes may
// already hold duplicates, which would make CREATE UNIQUE INDEX fail. Rows of
// one batch run in one transaction, so duplicates inside a batch are also
// skipped. The event_id is bound twice: last placeholder feeds the NOT EXISTS.
func buildIdempotentInsert(table string, names, types []string) string {
	sel := make([]string, len(names))
	for i := range names {
		sel[i] = fmt.Sprintf("CAST(? AS %s)", types[i])
	}
	return fmt.Sprintf(
		"INSERT INTO %s (%s) SELECT %s WHERE NOT EXISTS (SELECT 1 FROM %s WHERE event_id = ?)",
		table, strings.Join(names, ", "), strings.Join(sel, ", "), table,
	)
}

// ExportParquet writes the whole tracking_events table out as columnar Parquet at
// dst. DuckDB's COPY produces analyst-/Spark-readable Parquet.
func (w *Writer) ExportParquet(ctx context.Context, dst string) error {
	return w.ExportRelation(ctx, warehouse.TableName, dst)
}

// ExportRelation writes a whole table or view (name must be a trusted constant,
// never user input) to dst as Parquet.
func (w *Writer) ExportRelation(ctx context.Context, name, dst string) error {
	q := fmt.Sprintf("COPY %s TO '%s' (FORMAT PARQUET)", name, dst)
	if _, err := w.db.ExecContext(ctx, q); err != nil {
		return fmt.Errorf("export %s to parquet %q: %w", name, dst, err)
	}
	return nil
}

// Close closes the underlying database handle.
func (w *Writer) Close() error { return w.db.Close() }

// DB exposes the underlying *sql.DB so the read-only query layer (seller
// dashboards) can run aggregations over the same in-process handle instead of
// opening a second connection to the file (DuckDB single-writer file lock).
// Reads and the batch appends serialize through database/sql — the query side
// never writes.
func (w *Writer) DB() *sql.DB { return w.db }

// compile-time assertion that the adapter satisfies the seam.
var (
	_ warehouse.WarehouseWriter      = (*Writer)(nil)
	_ warehouse.ListingSellerWriter  = (*Writer)(nil)
	_ warehouse.IngestCounterWriter  = (*Writer)(nil)
	_ warehouse.EngagementFactWriter = (*Writer)(nil)
)
