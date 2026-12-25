package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
)

func (r *PostgresVoucherRepository) ListForUser(ctx context.Context, userID string, now time.Time, limit int) ([]Voucher, error) {
	if limit <= 0 {
		limit = 50
	}
	const q = `SELECT ` + voucherColumns + `, s.voucher_id IS NOT NULL
		FROM vouchers v LEFT JOIN voucher_saves s ON s.voucher_id = v.id AND s.user_id = $1
		WHERE v.id IN (SELECT id FROM vouchers WHERE owner_user_id = $1 UNION ALL SELECT voucher_id FROM voucher_saves WHERE user_id = $1)
			AND active AND archived_at IS NULL AND (quota = 0 OR used < quota)
			AND (starts_at IS NULL OR starts_at <= $2) AND (ends_at IS NULL OR ends_at > $2)
		ORDER BY owner_user_id = '', ends_at ASC NULLS LAST, code ASC LIMIT $3`
	rows, err := r.pool.Query(ctx, q, userID, now, limit)
	if err != nil {
		return nil, fmt.Errorf("list vouchers of a user: %w", err)
	}
	defer rows.Close()
	var out []Voucher
	for rows.Next() {
		var v Voucher
		if err := scanVoucher(rows, &v, &v.Saved); err != nil {
			return nil, fmt.Errorf("scan voucher: %w", err)
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

func (r *PostgresVoucherRepository) Save(ctx context.Context, userID, voucherID string, now time.Time, limit int) error {
	return postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		if err := LockLiveUsers(ctx, tx, r.tombstoneSecret, userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 1))`, userID); err != nil {
			return fmt.Errorf("lock voucher saves: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM voucher_saves s USING vouchers v
			WHERE s.user_id = $1 AND v.id = s.voucher_id AND (NOT v.active OR v.ends_at <= $2)`, userID, now); err != nil {
			return fmt.Errorf("drop dead voucher saves: %w", err)
		}
		var others int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM voucher_saves WHERE user_id = $1 AND voucher_id <> $2`, userID, voucherID).Scan(&others); err != nil {
			return fmt.Errorf("count voucher saves: %w", err)
		}
		if others >= limit {
			return ErrSaveLimit
		}
		_, err := tx.Exec(ctx, `INSERT INTO voucher_saves (user_id, voucher_id, saved_at) VALUES ($1, $2, $3) ON CONFLICT DO NOTHING`, userID, voucherID, now)
		var pgErr *pgconn.PgError
		if errors.As(err, &pgErr) && pgErr.Code == foreignKeyViolation {
			return ErrVoucherNotFound
		}
		if err != nil {
			return fmt.Errorf("save voucher: %w", err)
		}
		return nil
	})
}

func (r *PostgresVoucherRepository) Unsave(ctx context.Context, userID, voucherID string) error {
	if _, err := r.pool.Exec(ctx, `DELETE FROM voucher_saves WHERE user_id = $1 AND voucher_id = $2`, userID, voucherID); err != nil {
		return fmt.Errorf("remove voucher save: %w", err)
	}
	return nil
}
