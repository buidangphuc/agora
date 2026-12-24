package duckdb

import (
	"context"
	"database/sql"
	"fmt"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
)

const (
	purgeEventsSQL   = "DELETE FROM " + warehouse.TableName + " WHERE occurred_at < ?"
	purgeSessionsSQL = "DELETE FROM " + warehouse.GA4SessionsTableName + " WHERE ts < ?"
)

func (w *Writer) PurgeTracking(ctx context.Context, before time.Time) (events, sessions int64, err error) {
	tx, err := w.db.BeginTx(ctx, nil)
	if err != nil {
		return 0, 0, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback() }()
	if events, err = deleteBefore(ctx, tx, purgeEventsSQL, before); err != nil {
		return 0, 0, fmt.Errorf("purge %s: %w", warehouse.TableName, err)
	}
	if sessions, err = deleteBefore(ctx, tx, purgeSessionsSQL, before); err != nil {
		return 0, 0, fmt.Errorf("purge %s: %w", warehouse.GA4SessionsTableName, err)
	}
	if err := tx.Commit(); err != nil {
		return 0, 0, fmt.Errorf("commit purge: %w", err)
	}
	return events, sessions, nil
}

func deleteBefore(ctx context.Context, tx *sql.Tx, q string, before time.Time) (int64, error) {
	res, err := tx.ExecContext(ctx, q, before.UTC())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
