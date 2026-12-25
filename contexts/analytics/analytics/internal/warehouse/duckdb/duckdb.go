// Package duckdb is the analytics warehouse. It appends
// TrackingRecords into an embedded DuckDB database (columnar storage, analyst-
// queryable, no external service) and can export the table to columnar Parquet.
// It owns its own DDL, derived from warehouse.Schema.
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

func buildInsert(table string, names, types []string) string {
	return fmt.Sprintf("INSERT INTO %s (%s) VALUES (%s)", table, strings.Join(names, ", "), castPlaceholders(types))
}

// buildIdempotentInsert builds an anti-join append keyed on event_id for writers
// that handle one record at a time:
// INSERT ... SELECT CAST(? AS type)... WHERE NOT EXISTS (same event_id).
// The event_id is bound twice: the last placeholder feeds the NOT EXISTS. Every
// row scans the table, so batches use newRows with buildInsert instead.
func buildIdempotentInsert(table string, names, types []string) string {
	return fmt.Sprintf(
		"INSERT INTO %s (%s) SELECT %s WHERE NOT EXISTS (SELECT 1 FROM %s WHERE event_id = ?)",
		table, strings.Join(names, ", "), castPlaceholders(types), table,
	)
}

func castPlaceholders(types []string) string {
	sel := make([]string, len(types))
	for i, t := range types {
		sel[i] = fmt.Sprintf("CAST(? AS %s)", t)
	}
	return strings.Join(sel, ", ")
}

// newRows returns the rows of batch whose event_id is neither in table nor
// earlier in batch, in order. Kafka delivery is at-least-once, so a redelivered
// event must not create a second row; a unique index is not possible because
// existing volumes may already hold duplicates. It scans the table once per
// batch. Lookup then insert is safe only while one consumer writes the table.
func newRows[T any](ctx context.Context, tx *sql.Tx, table string, batch []T, eventID func(T) string) ([]T, error) {
	ids := make([]any, len(batch))
	for i, r := range batch {
		ids[i] = eventID(r)
	}
	marks := strings.TrimSuffix(strings.Repeat("?, ", len(ids)), ", ")
	rows, err := tx.QueryContext(ctx, fmt.Sprintf("SELECT event_id FROM %s WHERE event_id IN (%s)", table, marks), ids...)
	if err != nil {
		return nil, fmt.Errorf("lookup event ids in %s: %w", table, err)
	}
	defer rows.Close()
	seen := make(map[string]struct{}, len(batch))
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, fmt.Errorf("scan event id of %s: %w", table, err)
		}
		seen[id] = struct{}{}
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("lookup event ids in %s: %w", table, err)
	}
	fresh := make([]T, 0, len(batch))
	for _, r := range batch {
		id := eventID(r)
		if _, ok := seen[id]; ok {
			continue
		}
		seen[id] = struct{}{}
		fresh = append(fresh, r)
	}
	return fresh, nil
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
