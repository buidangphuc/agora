package ga4relay

import (
	"context"
	"database/sql"
	"fmt"
	"sync"
	"time"
)

// ledgerTTL is how long a sent order stays in the ledger.
const ledgerTTL = 90 * 24 * time.Hour

type relayState string

const (
	stateClaimed relayState = "claimed"
	stateSent    relayState = "sent"
)

// Ledger records orders relayed to GA4: a row is claimed before the send and
// marked sent after the 2xx.
type Ledger interface {
	Sent(ctx context.Context, orderID string) (bool, error)
	Claim(ctx context.Context, orderID string) (bool, error)
	Release(ctx context.Context, orderID string) error
	StuckClaims(ctx context.Context, olderThan time.Duration) (int64, error)
	MarkSent(ctx context.Context, orderID string) error
}

type sqlLedger struct {
	db  *sql.DB
	now func() time.Time
	mu  sync.Mutex
}

// NewSQLLedger returns a durable Ledger backed by table ga4_relay_sent.
func NewSQLLedger(ctx context.Context, db *sql.DB, now func() time.Time) (Ledger, error) {
	stateColumn := fmt.Sprintf("state VARCHAR DEFAULT '%s'", stateSent)
	if _, err := db.ExecContext(ctx, `CREATE TABLE IF NOT EXISTS ga4_relay_sent (
		order_id VARCHAR PRIMARY KEY,
		expires_micros BIGINT NOT NULL,
		`+stateColumn+`,
		claimed_micros BIGINT DEFAULT 0)`); err != nil {
		return nil, err
	}
	for _, stmt := range []string{
		`ALTER TABLE ga4_relay_sent ADD COLUMN IF NOT EXISTS ` + stateColumn,
		`ALTER TABLE ga4_relay_sent ADD COLUMN IF NOT EXISTS claimed_micros BIGINT DEFAULT 0`,
	} {
		if _, err := db.ExecContext(ctx, stmt); err != nil {
			return nil, err
		}
	}
	return &sqlLedger{db: db, now: now}, nil
}

func (l *sqlLedger) Sent(ctx context.Context, orderID string) (bool, error) {
	var n int
	err := l.db.QueryRowContext(ctx,
		`SELECT count(*) FROM ga4_relay_sent WHERE order_id = ? AND state = ? AND expires_micros > ?`,
		orderID, string(stateSent), l.now().UnixMicro()).Scan(&n)
	return n > 0, err
}

func (l *sqlLedger) Claim(ctx context.Context, orderID string) (bool, error) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	if _, err := l.db.ExecContext(ctx, `DELETE FROM ga4_relay_sent WHERE order_id = ? AND expires_micros <= ?`,
		orderID, now.UnixMicro()); err != nil {
		return false, err
	}
	var n int
	if err := l.db.QueryRowContext(ctx, `SELECT count(*) FROM ga4_relay_sent WHERE order_id = ?`, orderID).Scan(&n); err != nil {
		return false, err
	}
	if n > 0 {
		return false, nil
	}
	if _, err := l.db.ExecContext(ctx,
		`INSERT INTO ga4_relay_sent (order_id, expires_micros, state, claimed_micros) VALUES (?, ?, ?, ?)`,
		orderID, now.Add(ledgerTTL).UnixMicro(), string(stateClaimed), now.UnixMicro()); err != nil {
		return false, err
	}
	return true, nil
}

func (l *sqlLedger) Release(ctx context.Context, orderID string) error {
	_, err := l.db.ExecContext(ctx, `DELETE FROM ga4_relay_sent WHERE order_id = ? AND state = ?`, orderID, string(stateClaimed))
	return err
}

func (l *sqlLedger) StuckClaims(ctx context.Context, olderThan time.Duration) (int64, error) {
	now := l.now()
	var n int64
	err := l.db.QueryRowContext(ctx,
		`SELECT count(*) FROM ga4_relay_sent WHERE state = ? AND claimed_micros < ? AND expires_micros > ?`,
		string(stateClaimed), now.Add(-olderThan).UnixMicro(), now.UnixMicro()).Scan(&n)
	return n, err
}

func (l *sqlLedger) MarkSent(ctx context.Context, orderID string) error {
	_, err := l.db.ExecContext(ctx,
		`INSERT INTO ga4_relay_sent (order_id, expires_micros, state, claimed_micros) VALUES (?, ?, ?, ?)
		 ON CONFLICT (order_id) DO UPDATE SET expires_micros = excluded.expires_micros, state = excluded.state`,
		orderID, l.now().Add(ledgerTTL).UnixMicro(), string(stateSent), l.now().UnixMicro())
	return err
}

// Purger physically deletes expired rows and returns how many were removed.
type Purger interface {
	Purge(ctx context.Context) (int64, error)
}

func (l *sqlLedger) Purge(ctx context.Context) (int64, error) {
	res, err := l.db.ExecContext(ctx, `DELETE FROM ga4_relay_sent WHERE expires_micros <= ?`, l.now().UnixMicro())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
