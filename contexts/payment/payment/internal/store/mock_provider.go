package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type MockProviderPayment struct {
	ProviderTxnID string
	AttemptID     string
	Amount        int64
}

type MockProviderStore interface {
	RecordMockPayment(ctx context.Context, p MockProviderPayment) (MockProviderPayment, error)
	MockPayments(ctx context.Context, attemptID string) ([]MockProviderPayment, error)
}

type PgMockProviderStore struct {
	pool *pgxpool.Pool
}

func NewPgMockProviderStore(pool *pgxpool.Pool) *PgMockProviderStore {
	return &PgMockProviderStore{pool: pool}
}

func (s *PgMockProviderStore) RecordMockPayment(ctx context.Context, p MockProviderPayment) (MockProviderPayment, error) {
	if _, err := s.pool.Exec(ctx, `INSERT INTO mock_provider_payments (provider_txn_id, attempt_id, amount)
		VALUES ($1, $2, $3) ON CONFLICT (provider_txn_id) DO NOTHING`, p.ProviderTxnID, p.AttemptID, p.Amount); err != nil {
		return MockProviderPayment{}, fmt.Errorf("insert mock payment: %w", err)
	}
	rows, err := s.pool.Query(ctx, `SELECT provider_txn_id, attempt_id, amount FROM mock_provider_payments WHERE provider_txn_id = $1`, p.ProviderTxnID)
	if err != nil {
		return MockProviderPayment{}, fmt.Errorf("load mock payment: %w", err)
	}
	stored, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[MockProviderPayment])
	if err != nil {
		return MockProviderPayment{}, fmt.Errorf("load mock payment: %w", err)
	}
	return stored, nil
}

func (s *PgMockProviderStore) MockPayments(ctx context.Context, attemptID string) ([]MockProviderPayment, error) {
	rows, err := s.pool.Query(ctx, `SELECT provider_txn_id, attempt_id, amount FROM mock_provider_payments
		WHERE attempt_id = $1 ORDER BY created_at, provider_txn_id`, attemptID)
	if err != nil {
		return nil, fmt.Errorf("list mock payments: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[MockProviderPayment])
	if err != nil {
		return nil, fmt.Errorf("scan mock payments: %w", err)
	}
	return out, nil
}

var _ MockProviderStore = (*PgMockProviderStore)(nil)
