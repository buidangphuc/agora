package store

import (
	"context"
	"fmt"
)

type PayoutObligations struct {
	Available int64
	Held      int64
	Pending   int32
	Debt      int64
}

type ObligationsReader interface {
	PayoutObligations(ctx context.Context, userID string) (PayoutObligations, error)
}

func (r *PostgresLedgerRepository) PayoutObligations(ctx context.Context, userID string) (PayoutObligations, error) {
	w, err := sellerFundsOf(ctx, r.pool, userID)
	if err != nil {
		return PayoutObligations{}, err
	}
	out := PayoutObligations{Available: w.Withdrawable, Held: w.HeldOfBalance(), Debt: walletDebt(w.Balance)}
	const q = `SELECT COUNT(*) FROM payout_requests WHERE seller_id = $1 AND status = ANY($2)`
	if err := r.pool.QueryRow(ctx, q, userID, openPayouts).Scan(&out.Pending); err != nil {
		return PayoutObligations{}, fmt.Errorf("count pending payouts: %w", err)
	}
	return out, nil
}

func (r *PostgresWalletRepository) EraseAccount(ctx context.Context, userID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin erasure tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	if err := lockSeller(ctx, tx, userID); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `INSERT INTO erased_accounts (user_id) VALUES ($1) ON CONFLICT DO NOTHING`, userID); err != nil {
		return fmt.Errorf("note the erased account: %w", err)
	}
	if _, err := tx.Exec(ctx, `UPDATE payout_requests SET account_number = '', account_name = ''
		WHERE seller_id = $1 AND (account_number <> '' OR account_name <> '')`, userID); err != nil {
		return fmt.Errorf("empty the bank details: %w", err)
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit erasure: %w", err)
	}
	return nil
}

var _ ObligationsReader = (*PostgresLedgerRepository)(nil)
