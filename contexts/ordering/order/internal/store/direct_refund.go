package store

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
)

type DirectRefund struct {
	OrderID    string
	RefundKey  string
	Amount     int64
	XuAmount   int64
	RefundedAt time.Time
}

type RecordedRefund struct {
	Refund             DirectRefund
	Order              Order
	CumulativeRefunded int64
}

type DirectRefundOutboxBuilder func(refund RecordedRefund) (outbox.Row, error)

func WithDirectRefundOutbox(b DirectRefundOutboxBuilder) OrderRepoOption {
	return func(c *orderRepoConfig) { c.directRefundOutbox = b }
}

func (o Order) GoodsAmount() int64 { return goodsAmount(o.Value(), o.ShippingFee) }

func (o Order) Value() int64 { return o.TotalAmount + o.XuAmount }

func goodsAmount(value, shipping int64) int64 {
	if value > shipping {
		return value - shipping
	}
	return value
}

func (r *PostgresOrderRepository) RecordDirectRefund(ctx context.Context, refund DirectRefund) (bool, error) {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return false, fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var o Order
	if err := scanOrder(tx.QueryRow(ctx, `SELECT `+orderColumns+` FROM orders WHERE id = $1 FOR UPDATE`, refund.OrderID), &o); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, ErrOrderNotFound
		}
		return false, fmt.Errorf("lock order %q: %w", refund.OrderID, err)
	}
	tag, err := tx.Exec(ctx, `INSERT INTO order_direct_refunds (refund_key, order_id, amount, refunded_at)
		VALUES ($1, $2, $3, $4) ON CONFLICT (refund_key) DO NOTHING`, refund.RefundKey, o.ID, refund.Amount, refund.RefundedAt)
	if err != nil {
		return false, fmt.Errorf("record direct refund of order %q: %w", o.ID, err)
	}
	if tag.RowsAffected() == 0 {
		return false, nil
	}
	if err := tx.QueryRow(ctx, `UPDATE orders SET direct_refunded_amount = direct_refunded_amount + $2, updated_at = now()
		WHERE id = $1 RETURNING direct_refunded_amount`, o.ID, refund.Amount).Scan(&o.DirectRefundedAmount); err != nil {
		return false, fmt.Errorf("add direct refund to order %q: %w", o.ID, err)
	}
	returned, err := settledReturns(ctx, tx, o.ID)
	if err != nil {
		return false, err
	}
	refunded := returned + o.DirectRefundedAmount
	allGoodsUndone, err := countDirectRefund(ctx, tx, o, refund.Amount)
	if err != nil {
		return false, err
	}
	if r.directRefundOutbox != nil {
		if o.Items, err = loadOrderItems(ctx, tx, o.ID); err != nil {
			return false, fmt.Errorf("load items of order %q: %w", o.ID, err)
		}
		row, err := r.directRefundOutbox(RecordedRefund{Refund: refund, Order: o, CumulativeRefunded: refunded})
		if err != nil {
			return false, fmt.Errorf("build direct refund outbox row: %w", err)
		}
		if err := r.outbox.EnqueueTx(ctx, tx, row); err != nil {
			return false, err
		}
	}
	if r.listingSalesOutbox != nil && allGoodsUndone {
		if err := reverseOrderSales(ctx, tx, r.outbox, r.listingSalesOutbox, o.ID); err != nil {
			return false, err
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return false, fmt.Errorf("commit tx: %w", err)
	}
	return true, nil
}

func settledReturns(ctx context.Context, tx pgx.Tx, orderID string) (int64, error) {
	var sum int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(refund_amount), 0) FROM order_returns WHERE order_id = $1 AND status = ANY($2)`,
		orderID, []int32{int32(ReturnStatusRefundDecided)}).Scan(&sum); err != nil {
		return 0, fmt.Errorf("sum refunds of order %q: %w", orderID, err)
	}
	return sum, nil
}

func countDirectRefund(ctx context.Context, tx pgx.Tx, o Order, amount int64) (allGoodsUndone bool, err error) {
	goods := min(amount, o.GoodsPaid-o.UndoneGoods)
	shipping := min(amount-goods, o.ShippingPaid-o.UndoneShipping)
	if amount > goods+shipping {
		slog.WarnContext(ctx, "a direct refund is above what is left of the order", "order_id", o.ID)
	}
	if _, err := tx.Exec(ctx, `UPDATE orders SET undone_goods = undone_goods + $2, undone_shipping = undone_shipping + $3 WHERE id = $1`,
		o.ID, goods, shipping); err != nil {
		return false, fmt.Errorf("count the direct refund of order %q: %w", o.ID, err)
	}
	if o.GoodsPaid > 0 {
		return o.UndoneGoods+goods == o.GoodsPaid, nil
	}
	return o.UndoneShipping+shipping == o.ShippingPaid, nil
}
