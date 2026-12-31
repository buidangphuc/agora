package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

// AccountStatusBanned is the stored word of a banned account.
var AccountStatusBanned = enumtext.Of(identityv1.UserStatus_USER_STATUS_BANNED)

var ErrSellerBanned = errors.New("seller account is banned")

func (r *PostgresWalletRepository) ApplyAccountStatus(ctx context.Context, userID string, status identityv1.UserStatus, changedAt time.Time) error {
	return r.underSellerLock(ctx, userID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO payment_account_status (user_id, status, changed_at) VALUES ($1, $2, $3)
			ON CONFLICT (user_id) DO UPDATE SET status = EXCLUDED.status, changed_at = EXCLUDED.changed_at
			WHERE payment_account_status.changed_at < EXCLUDED.changed_at`, userID, enumtext.Of(status), changedAt); err != nil {
			return fmt.Errorf("store account status: %w", err)
		}
		return nil
	})
}

func (r *PostgresWalletRepository) DeleteAccountStatus(ctx context.Context, userID string) error {
	return r.underSellerLock(ctx, userID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM payment_account_status WHERE user_id = $1`, userID); err != nil {
			return fmt.Errorf("delete account status: %w", err)
		}
		return nil
	})
}

func (r *PostgresWalletRepository) underSellerLock(ctx context.Context, sellerID string, fn func(pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin account status tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockSeller(ctx, tx, sellerID); err != nil {
		return err
	}
	if err := fn(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit account status: %w", err)
	}
	return nil
}

func (r *PostgresWalletRepository) BannedSellers(ctx context.Context, sellerIDs []string) (map[string]bool, error) {
	rows, err := r.pool.Query(ctx, `SELECT user_id FROM payment_account_status WHERE user_id = ANY($1) AND status = $2`, sellerIDs, AccountStatusBanned)
	if err != nil {
		return nil, fmt.Errorf("list banned sellers: %w", err)
	}
	ids, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("scan banned sellers: %w", err)
	}
	banned := make(map[string]bool, len(ids))
	for _, id := range ids {
		banned[id] = true
	}
	return banned, nil
}

func checkNotBanned(ctx context.Context, q DBTX, sellerID string) error {
	var banned bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM payment_account_status WHERE user_id = $1 AND status = $2)`, sellerID, AccountStatusBanned).Scan(&banned); err != nil {
		return fmt.Errorf("read account status: %w", err)
	}
	if banned {
		return ErrSellerBanned
	}
	return nil
}
