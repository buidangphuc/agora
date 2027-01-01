package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

type OpenDebt struct {
	SellerDebt
	Amount, OpenPayouts int64
}

const debtColumns = `id, seller_id, cause, cause_batch_id, order_id, peak_amount, opened_at`

func scanDebt(row pgx.CollectableRow) (SellerDebt, error) {
	var d SellerDebt
	var cause string
	if err := row.Scan(&d.ID, &d.SellerID, &cause, &d.CauseBatchID, &d.OrderID, &d.PeakAmount, &d.OpenedAt); err != nil {
		return d, err
	}
	d.Cause, _ = enumtext.Parse[paymentv1.SellerDebtCause](cause)
	return d, nil
}

type sellerSum struct {
	SellerID string
	Sum      int64
}

func sumsBySeller(ctx context.Context, tx pgx.Tx, sql string, args ...any) (map[string]int64, error) {
	rows, err := tx.Query(ctx, sql, args...)
	if err != nil {
		return nil, err
	}
	all, err := pgx.CollectRows(rows, pgx.RowToStructByPos[sellerSum])
	if err != nil {
		return nil, err
	}
	out := make(map[string]int64, len(all))
	for _, s := range all {
		out[s.SellerID] = s.Sum
	}
	return out, nil
}

// OwedBy is what a debt stands at now, false with an ERROR line when the books say that nothing is owed.
func OwedBy(ctx context.Context, d SellerDebt, balance int64) (int64, bool) {
	if balance < 0 {
		return -balance, true
	}
	slog.ErrorContext(ctx, "open debt without a negative balance", "debt_id", d.ID)
	return 0, false
}

func debtPage(ctx context.Context, tx pgx.Tx, after ListPosition, limit int) ([]SellerDebt, error) {
	rows, err := tx.Query(ctx, `SELECT `+debtColumns+` FROM seller_debts
		WHERE closed_at IS NULL AND (opened_at, id) > ($1, $2) ORDER BY opened_at, id LIMIT $3`, after.At, after.ID, limit)
	if err != nil {
		return nil, err
	}
	return pgx.CollectRows(rows, scanDebt)
}

func owedRows(ctx context.Context, tx pgx.Tx, page []SellerDebt) ([]OpenDebt, error) {
	sellers := make([]string, len(page))
	for i, d := range page {
		sellers[i] = d.SellerID
	}
	balances, err := sumsBySeller(ctx, tx, `SELECT owner_id, SUM(amount)::BIGINT FROM ledger_entries
		WHERE account = $1 AND owner_id = ANY($2) GROUP BY owner_id`, string(books.Seller), sellers)
	if err != nil {
		return nil, err
	}
	payouts, err := sumsBySeller(ctx, tx, `SELECT seller_id, SUM(amount)::BIGINT FROM payout_requests
		WHERE seller_id = ANY($1) AND status = ANY($2) GROUP BY seller_id`, sellers, openPayoutStatuses)
	if err != nil {
		return nil, err
	}
	var out []OpenDebt
	for _, d := range page {
		if owed, ok := OwedBy(ctx, d, balances[d.SellerID]); ok {
			out = append(out, OpenDebt{SellerDebt: d, Amount: owed, OpenPayouts: payouts[d.SellerID]})
		}
	}
	return out, nil
}

func (c *PostgresCorrections) ListOpenDebts(ctx context.Context, after ListPosition, limit int) ([]OpenDebt, int64, error) {
	var out []OpenDebt
	var total int64
	err := pgx.BeginTxFunc(ctx, c.pool, pgx.TxOptions{IsoLevel: pgx.RepeatableRead, AccessMode: pgx.ReadOnly}, func(tx pgx.Tx) error {
		if err := tx.QueryRow(ctx, `SELECT COUNT(*) FROM seller_debts WHERE closed_at IS NULL`).Scan(&total); err != nil {
			return err
		}
		for len(out) < limit {
			page, err := debtPage(ctx, tx, after, limit)
			if err != nil {
				return err
			}
			kept, err := owedRows(ctx, tx, page)
			if err != nil {
				return err
			}
			out = append(out, kept...)
			if len(page) < limit {
				break
			}
			after = ListPosition{At: page[limit-1].OpenedAt, ID: page[limit-1].ID}
		}
		out = out[:min(limit, len(out))]
		return nil
	})
	if err != nil {
		return nil, 0, fmt.Errorf("list open debts: %w", err)
	}
	return out, total, nil
}

func (c *PostgresCorrections) OpenDebtOf(ctx context.Context, sellerID string) (SellerDebt, bool, error) {
	rows, err := c.pool.Query(ctx, `SELECT `+debtColumns+` FROM seller_debts WHERE seller_id = $1 AND closed_at IS NULL`, sellerID)
	if err != nil {
		return SellerDebt{}, false, fmt.Errorf("read the open debt: %w", err)
	}
	d, err := pgx.CollectExactlyOneRow(rows, scanDebt)
	if errors.Is(err, pgx.ErrNoRows) {
		return SellerDebt{}, false, nil
	}
	if err != nil {
		return SellerDebt{}, false, fmt.Errorf("read the open debt: %w", err)
	}
	return d, true, nil
}
