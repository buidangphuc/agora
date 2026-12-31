package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/packages/go/pkg/undocalc"
)

type CodReturnRepository interface {
	ValueReturn(ctx context.Context, id string) (OrderReturn, error)
	ListValuable(ctx context.Context, approvedBefore time.Time, limit int) ([]OrderReturn, error)
	ListXuReturnOwed(ctx context.Context, afterID string, limit int) ([]OrderReturn, error)
	ClearXuReturnOwed(ctx context.Context, id string) error
}

func WithCodShareReversedOutbox(b ReturnOutboxBuilder) ReturnRepoOption {
	return func(c *returnRepoConfig) { c.reversedOutbox = b }
}

type ReturnParts struct {
	Cash, Xu, Voucher int64
}

func (o Order) HasPlatformShare() bool {
	return o.PaidAt == nil && (o.XuAmount > 0 || o.PlatformDiscountAmount > 0)
}

func (o Order) PartsOf(before, amount int64) ReturnParts {
	return splitReturn(returnedSale{total: o.TotalAmount, xu: o.XuAmount, platform: o.PlatformDiscountAmount}, before, amount)
}

func splitReturn(sale returnedSale, before, amount int64) ReturnParts {
	value := sale.total + sale.xu
	delta := func(part int64) int64 {
		return undocalc.Share(part, before+amount, value) - undocalc.Share(part, before, value)
	}
	xu := delta(sale.xu)
	return ReturnParts{Cash: amount - xu, Xu: xu, Voucher: delta(sale.platform)}
}

func (r *PostgresReturnRepository) valueReturn(ctx context.Context, tx pgx.Tx, ret OrderReturn, sale returnedSale) (OrderReturn, error) {
	if ret.ValuedAt != nil || sale.paidAt != nil || sale.xu+sale.platform == 0 {
		return ret, nil
	}
	var before int64
	if err := tx.QueryRow(ctx, `SELECT COALESCE(SUM(refund_amount), 0)::BIGINT FROM order_returns
		WHERE order_id = $1 AND valued_at IS NOT NULL`, ret.OrderID).Scan(&before); err != nil {
		return OrderReturn{}, fmt.Errorf("sum valued returns of order %q: %w", ret.OrderID, err)
	}
	p := splitReturn(sale, before, ret.RefundAmount)
	var valued OrderReturn
	if err := scanReturn(tx.QueryRow(ctx, `UPDATE order_returns
		SET cash_part = $2, xu_part = $3::BIGINT, voucher_part = $4, valued_at = now(), xu_return_owed = $3::BIGINT > 0, updated_at = now()
		WHERE id = $1 RETURNING `+returnColumns, ret.ID, p.Cash, p.Xu, p.Voucher), &valued); err != nil {
		return OrderReturn{}, fmt.Errorf("value return %q: %w", ret.ID, err)
	}
	if r.reversedOutbox != nil && p.Xu+p.Voucher > 0 {
		row, err := r.reversedOutbox(valued, sale.currency)
		if err != nil {
			return OrderReturn{}, fmt.Errorf("build platform share reversed outbox row: %w", err)
		}
		if err := r.outbox.EnqueueTx(ctx, tx, row); err != nil {
			return OrderReturn{}, err
		}
	}
	return valued, nil
}

func (r *PostgresReturnRepository) ValueReturn(ctx context.Context, id string) (OrderReturn, error) {
	var ret OrderReturn
	err := pgx.BeginFunc(ctx, r.pool, func(tx pgx.Tx) error {
		sale, found, err := lockReturnOrder(ctx, tx, id)
		if err != nil {
			return err
		}
		err = scanReturn(tx.QueryRow(ctx, `SELECT `+returnColumns+` FROM order_returns WHERE id = $1 FOR UPDATE`, id), &ret)
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrReturnNotFound
		}
		if err != nil {
			return fmt.Errorf("lock return %q: %w", id, err)
		}
		if !found || ret.Status != ReturnStatusApproved {
			return nil
		}
		ret, err = r.valueReturn(ctx, tx, ret, sale)
		return err
	})
	if err != nil {
		return OrderReturn{}, err
	}
	return ret, nil
}

func (r *PostgresReturnRepository) ListValuable(ctx context.Context, approvedBefore time.Time, limit int) ([]OrderReturn, error) {
	const q = `SELECT ` + returnColumns + ` FROM order_returns
		WHERE status = $1 AND valued_at IS NULL AND status_changed_at <= $2
		  AND EXISTS (SELECT 1 FROM orders o WHERE o.id = order_returns.order_id AND o.paid_at IS NULL
		    AND (o.xu_amount > 0 OR o.platform_discount_amount > 0))
		ORDER BY status_changed_at, id LIMIT $3`
	return r.listDue(ctx, q, ReturnStatusApproved, approvedBefore, limit, "valuable")
}

func (r *PostgresReturnRepository) ListXuReturnOwed(ctx context.Context, afterID string, limit int) ([]OrderReturn, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+returnColumns+` FROM order_returns WHERE xu_return_owed AND id > $1 ORDER BY id LIMIT $2`, afterID, limit)
	if err != nil {
		return nil, fmt.Errorf("list returns owing xu: %w", err)
	}
	return pgx.CollectRows(rows, func(row pgx.CollectableRow) (OrderReturn, error) {
		var ret OrderReturn
		err := scanReturn(row, &ret)
		return ret, err
	})
}

func (r *PostgresReturnRepository) ClearXuReturnOwed(ctx context.Context, id string) error {
	if _, err := r.pool.Exec(ctx, `UPDATE order_returns SET xu_return_owed = false WHERE id = $1`, id); err != nil {
		return fmt.Errorf("clear the owed xu of return %q: %w", id, err)
	}
	return nil
}
