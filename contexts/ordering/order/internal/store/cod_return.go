package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

type CodReturnRepository interface {
	ReportCashPaid(ctx context.Context, returnID string) (OrderReturn, error)
	ConfirmCash(ctx context.Context, returnID string) (OrderReturn, error)
	CloseCash(ctx context.Context, returnID, note string) (OrderReturn, error)
	ListReportedCash(ctx context.Context, before time.Time, limit int) ([]string, error)
	FinishReportedCash(ctx context.Context, returnID string) (OrderReturn, error)
	ListXuReturnOwed(ctx context.Context, afterID string, limit int) ([]OrderReturn, error)
	ClearXuReturnOwed(ctx context.Context, id string) error
}

func WithCodShareReversedOutbox(b ReturnOutboxBuilder) ReturnRepoOption {
	return func(c *returnRepoConfig) { c.reversedOutbox = b }
}

type ReturnParts struct {
	Cash, Xu, Voucher int64
}

func (r *PostgresReturnRepository) ListXuReturnOwed(ctx context.Context, afterID string, limit int) ([]OrderReturn, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+returnColumns+` FROM order_returns
		WHERE id IN (SELECT return_id FROM order_undos WHERE xu_owed) AND id > $1 ORDER BY id LIMIT $2`, afterID, limit)
	if err != nil {
		return nil, fmt.Errorf("list returns owing xu: %w", err)
	}
	returns, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (OrderReturn, error) {
		var ret OrderReturn
		err := scanReturn(row, &ret)
		return ret, err
	})
	if err != nil {
		return nil, fmt.Errorf("list returns owing xu: %w", err)
	}
	return returns, attachUndos(ctx, r.pool, returns)
}

func (r *PostgresReturnRepository) ClearXuReturnOwed(ctx context.Context, id string) error {
	if _, err := r.pool.Exec(ctx, `UPDATE order_undos SET xu_owed = false WHERE return_id = $1`, id); err != nil {
		return fmt.Errorf("clear the owed xu of return %q: %w", id, err)
	}
	return nil
}
