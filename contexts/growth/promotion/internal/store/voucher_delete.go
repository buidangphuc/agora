package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
)

const foreignKeyViolation = "23503"

func (r *PostgresVoucherRepository) Delete(ctx context.Context, id string, now time.Time, confirm DeletionConfirm) (bool, error) {
	archived := false
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		var v Voucher
		if err := scanVoucher(tx.QueryRow(ctx, `SELECT `+voucherColumns+` FROM vouchers WHERE id = $1 FOR UPDATE`, id), &v); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrVoucherNotFound
			}
			return fmt.Errorf("lock voucher %q: %w", id, err)
		}
		if err := v.CheckDeletable(now); err != nil {
			return err
		}
		if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM voucher_reservations WHERE voucher_id = $1)`, id).Scan(&archived); err != nil {
			return fmt.Errorf("look for reservations of voucher %q: %w", id, err)
		}
		if err := confirm(v, archived); err != nil {
			return err
		}
		if !archived {
			if _, err := tx.Exec(ctx, `DELETE FROM vouchers WHERE id = $1`, id); err != nil {
				return fmt.Errorf("delete voucher %q: %w", id, err)
			}
			return nil
		}
		if _, err := tx.Exec(ctx, `DELETE FROM voucher_saves WHERE voucher_id = $1`, id); err != nil {
			return fmt.Errorf("delete the saves of voucher %q: %w", id, err)
		}
		if _, err := tx.Exec(ctx, `UPDATE vouchers SET archived_at = $2, active = false, deactivated_at = COALESCE(deactivated_at, $2), updated_at = now()
			WHERE id = $1`, id, now); err != nil {
			return fmt.Errorf("archive voucher %q: %w", id, err)
		}
		return nil
	})
	if err != nil {
		return false, err
	}
	return archived, nil
}

func holdVoucherRow(ctx context.Context, tx pgx.Tx, id string) error {
	var archived bool
	err := tx.QueryRow(ctx, `SELECT archived_at IS NOT NULL FROM vouchers WHERE id = $1 FOR KEY SHARE`, id).Scan(&archived)
	switch {
	case errors.Is(err, pgx.ErrNoRows):
		return ErrVoucherNotFound
	case err != nil:
		return fmt.Errorf("hold voucher %q: %w", id, err)
	case archived:
		return ErrVoucherInactive
	}
	return nil
}
