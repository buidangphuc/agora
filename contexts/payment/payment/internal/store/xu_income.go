package store

import (
	"context"
	"fmt"
	"time"
)

type XuIncome struct {
	Xu    int64
	Sales int64
}

const xuIncomeSQL = `SELECT seller_id, SUM(xu)::BIGINT, SUM(sales)::BIGINT FROM (
		SELECT c.seller_id, t.xu_amount - t.refunded_xu AS xu,
			t.amount + t.xu_amount - t.refunded_amount - t.refunded_xu AS sales
		FROM wallet_ledger c JOIN payment_transactions t ON t.id = c.reference_id
		WHERE c.type = 'ORDER_SETTLEMENT' AND c.seller_id = ANY($1) AND c.created_at >= $2
		UNION ALL
		SELECT s.seller_id, s.xu_amount - r.xu, s.cash_amount + s.xu_amount - r.xu
		FROM cod_sales s
		CROSS JOIN LATERAL (SELECT COALESCE(SUM(xu_amount), 0) AS xu FROM cod_share_reversals WHERE order_id = s.order_id) r
		WHERE s.seller_id = ANY($1) AND s.created_at >= $2
	) sold GROUP BY seller_id`

func (r *PostgresLedgerRepository) XuIncome(ctx context.Context, sellerIDs []string, since time.Time) (map[string]XuIncome, error) {
	rows, err := r.pool.Query(ctx, xuIncomeSQL, sellerIDs, since)
	if err != nil {
		return nil, fmt.Errorf("load xu income: %w", err)
	}
	defer rows.Close()
	out := make(map[string]XuIncome, len(sellerIDs))
	for rows.Next() {
		var seller string
		var income XuIncome
		if err := rows.Scan(&seller, &income.Xu, &income.Sales); err != nil {
			return nil, fmt.Errorf("scan xu income: %w", err)
		}
		out[seller] = income
	}
	return out, rows.Err()
}
