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
	ListXuOwed(ctx context.Context, afterID string, limit int) ([]Undo, error)
	ClearXuOwed(ctx context.Context, undoID string) error
}

func WithCodShareReversedOutbox(b ReturnOutboxBuilder) ReturnRepoOption {
	return func(c *returnRepoConfig) { c.reversedOutbox = b }
}

type ReturnParts struct {
	Cash, Xu, Voucher int64
}

func (r *PostgresReturnRepository) ListXuOwed(ctx context.Context, afterID string, limit int) ([]Undo, error) {
	rows, err := r.pool.Query(ctx, `SELECT `+undoColumns+` FROM order_undos WHERE xu_owed AND id > $1 ORDER BY id LIMIT $2`, afterID, limit)
	if err != nil {
		return nil, fmt.Errorf("list undos owing xu: %w", err)
	}
	undos, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (Undo, error) {
		var u Undo
		err := scanUndo(row, &u)
		return u, err
	})
	if err != nil {
		return nil, fmt.Errorf("list undos owing xu: %w", err)
	}
	return undos, nil
}

func (r *PostgresReturnRepository) ClearXuOwed(ctx context.Context, undoID string) error {
	if _, err := r.pool.Exec(ctx, `UPDATE order_undos SET xu_owed = false WHERE id = $1`, undoID); err != nil {
		return fmt.Errorf("clear the owed xu of undo %q: %w", undoID, err)
	}
	return nil
}
