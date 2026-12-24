package ga4relay

import (
	"context"
	"database/sql"
	"errors"
	"sync"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
)

type sqlMappingStore struct {
	db     *sql.DB
	now    func() time.Time
	secret string
	mu     sync.Mutex
}

// NewSQLMappingStore returns a durable MappingStore backed by ga4_relay_client_map
// (30d TTL) and ga4_relay_erased, whose keys are HMACs under tombstoneSecret.
func NewSQLMappingStore(ctx context.Context, db *sql.DB, now func() time.Time, tombstoneSecret string) (MappingStore, error) {
	for _, ddl := range []string{
		`CREATE TABLE IF NOT EXISTS ga4_relay_client_map (
		buyer_id VARCHAR PRIMARY KEY,
		client_id VARCHAR NOT NULL,
		expires_micros BIGINT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS ga4_relay_erased (
		user_hmac VARCHAR PRIMARY KEY,
		erased_at TIMESTAMP NOT NULL)`,
	} {
		if _, err := db.ExecContext(ctx, ddl); err != nil {
			return nil, err
		}
	}
	return &sqlMappingStore{db: db, now: now, secret: tombstoneSecret}, nil
}

func (s *sqlMappingStore) Get(ctx context.Context, buyerID string) (string, bool, error) {
	var id string
	err := s.db.QueryRowContext(ctx,
		`SELECT client_id FROM ga4_relay_client_map WHERE buyer_id = ? AND expires_micros > ?`,
		buyerID, s.now().UnixMicro()).Scan(&id)
	if errors.Is(err, sql.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, err
	}
	return id, true, nil
}

func (s *sqlMappingStore) Put(ctx context.Context, buyerID, clientID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx,
		`INSERT INTO ga4_relay_client_map (buyer_id, client_id, expires_micros)
		 SELECT CAST(? AS VARCHAR), CAST(? AS VARCHAR), CAST(? AS BIGINT)
		 WHERE NOT EXISTS (SELECT 1 FROM ga4_relay_erased WHERE user_hmac = ?)
		 ON CONFLICT (buyer_id) DO UPDATE SET client_id = excluded.client_id, expires_micros = excluded.expires_micros`,
		buyerID, clientID, s.now().Add(mappingTTL).UnixMicro(), warehouse.UserHMAC(s.secret, buyerID))
	return err
}

func (s *sqlMappingStore) Delete(ctx context.Context, buyerID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	_, err := s.db.ExecContext(ctx, `DELETE FROM ga4_relay_client_map WHERE buyer_id = ?`, buyerID)
	return err
}

func (s *sqlMappingStore) Erase(ctx context.Context, buyerID string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback() }()
	if _, err := tx.ExecContext(ctx, `INSERT INTO ga4_relay_erased (user_hmac, erased_at) VALUES (?, ?) ON CONFLICT DO NOTHING`,
		warehouse.UserHMAC(s.secret, buyerID), s.now().UTC()); err != nil {
		return err
	}
	if _, err := tx.ExecContext(ctx, `DELETE FROM ga4_relay_client_map WHERE buyer_id = ?`, buyerID); err != nil {
		return err
	}
	return tx.Commit()
}

func (s *sqlMappingStore) Purge(ctx context.Context) (int64, error) {
	res, err := s.db.ExecContext(ctx, `DELETE FROM ga4_relay_client_map WHERE expires_micros <= ?`, s.now().UnixMicro())
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}
