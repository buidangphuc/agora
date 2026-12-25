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
	SendMockRefund(ctx context.Context, r MockProviderRefund, failures int) (MockProviderRefund, error)
	MockRefund(ctx context.Context, id string) (MockProviderRefund, bool, error)
}

type MockProviderRefund struct {
	ID            string
	ProviderTxnID string
	Amount        int64
	Sends         int
	Paid          bool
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

func (s *PgMockProviderStore) SendMockRefund(ctx context.Context, r MockProviderRefund, failures int) (MockProviderRefund, error) {
	rows, err := s.pool.Query(ctx, `INSERT INTO mock_provider_refunds AS m (id, provider_txn_id, amount, sends, paid) VALUES ($1, $2, $3, 1, $4 < 1)
		ON CONFLICT (id) DO UPDATE SET sends = m.sends + 1, paid = m.paid OR m.sends + 1 > $4
		RETURNING id, provider_txn_id, amount, sends, paid`, r.ID, r.ProviderTxnID, r.Amount, failures)
	if err != nil {
		return MockProviderRefund{}, fmt.Errorf("send mock refund: %w", err)
	}
	out, err := pgx.CollectExactlyOneRow(rows, pgx.RowToStructByPos[MockProviderRefund])
	if err != nil {
		return MockProviderRefund{}, fmt.Errorf("send mock refund: %w", err)
	}
	return out, nil
}

func (s *PgMockProviderStore) MockRefund(ctx context.Context, id string) (MockProviderRefund, bool, error) {
	rows, err := s.pool.Query(ctx, `SELECT id, provider_txn_id, amount, sends, paid FROM mock_provider_refunds WHERE id = $1`, id)
	if err != nil {
		return MockProviderRefund{}, false, fmt.Errorf("load mock refund: %w", err)
	}
	found, err := pgx.CollectRows(rows, pgx.RowToStructByPos[MockProviderRefund])
	if err != nil {
		return MockProviderRefund{}, false, fmt.Errorf("load mock refund: %w", err)
	}
	if len(found) == 0 {
		return MockProviderRefund{}, false, nil
	}
	return found[0], true, nil
}

var _ MockProviderStore = (*PgMockProviderStore)(nil)
