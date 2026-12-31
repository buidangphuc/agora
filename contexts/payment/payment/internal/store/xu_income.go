package store

import (
	"context"
	"fmt"
	"time"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
)

type XuIncome struct {
	Xu    int64
	Sales int64
}

const xuIncomeSQL = `SELECT seller_id, SUM(xu)::BIGINT, SUM(sales)::BIGINT FROM (
		SELECT b.seller_id, t.xu_amount - t.refunded_xu AS xu,
			t.amount + t.xu_amount - t.refunded_amount - t.refunded_xu AS sales
		FROM ledger_batches b
		CROSS JOIN LATERAL (SELECT * FROM payment_transactions WHERE order_id = b.order_id AND status = ANY($3)
			ORDER BY created_at DESC, id DESC LIMIT 1) t
		WHERE b.kind = $4 AND b.seller_id = ANY($1) AND b.created_at >= $2
		UNION ALL
		SELECT s.seller_id, s.xu_amount - u.xu, s.cash_amount + s.xu_amount - u.xu
		FROM cod_sales s
		CROSS JOIN LATERAL (SELECT COALESCE(SUM(xu), 0) AS xu FROM payment_undos
			WHERE order_id = s.order_id AND channel = $5 AND state = $6) u
		WHERE s.seller_id = ANY($1) AND s.created_at >= $2
	) sold GROUP BY seller_id`

func (r *PostgresLedgerRepository) XuIncome(ctx context.Context, sellerIDs []string, since time.Time) (map[string]XuIncome, error) {
	rows, err := r.pool.Query(ctx, xuIncomeSQL, sellerIDs, since, settledStatuses, string(books.KindSale), UndoChannelSellerCash, UndoBooked)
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
