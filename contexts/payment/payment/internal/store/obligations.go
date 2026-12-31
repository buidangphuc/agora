package store

import (
	"context"
	"fmt"
)

const MaskedText = "Đã xóa"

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

func (r *PostgresWalletRepository) EraseSellerPayouts(ctx context.Context, userID string) error {
	const q = `UPDATE payout_requests SET account_number = $2, account_name = $2
		WHERE seller_id = $1 AND (account_number <> $2 OR account_name <> $2)`
	if _, err := r.pool.Exec(ctx, q, userID, MaskedText); err != nil {
		return fmt.Errorf("mask seller payouts: %w", err)
	}
	return nil
}

var _ ObligationsReader = (*PostgresLedgerRepository)(nil)
