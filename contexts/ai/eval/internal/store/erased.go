package store

import (
	"context"

	"github.com/jackc/pgx/v5"
)

func LockUserForErasure(ctx context.Context, tx pgx.Tx, userHMAC string) error {
	_, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, userHMAC)
	return err
}

func LockUserForIngest(ctx context.Context, tx pgx.Tx, userHMAC string) (bool, error) {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock_shared(hashtextextended($1, 0))`, userHMAC); err != nil {
		return false, err
	}
	var erased bool
	err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM eval_erased_users WHERE user_hmac = $1)`, userHMAC).Scan(&erased)
	return !erased, err
}
