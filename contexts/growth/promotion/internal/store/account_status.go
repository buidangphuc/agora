package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
)

const (
	AccountStatusActive     = "active"
	AccountStatusRestricted = "restricted"
	AccountStatusSuspended  = "suspended"
	AccountStatusBanned     = "banned"
)

type AccountStatus struct {
	Status    string
	Until     *time.Time
	ChangedAt time.Time
}

func (a AccountStatus) Banned() bool { return a.Status == AccountStatusBanned }

func (a AccountStatus) Suspended(now time.Time) bool {
	return a.Status == AccountStatusSuspended && (a.Until == nil || a.Until.After(now))
}

func blockedSellerSQL(sellerColumn, nowParam string) string {
	return accountStatusSQL(sellerColumn, `a.status = '`+AccountStatusBanned+`' OR `+suspendedSQL(nowParam))
}

func suspendedSellerSQL(sellerColumn, nowParam string) string {
	return accountStatusSQL(sellerColumn, suspendedSQL(nowParam))
}

func accountStatusSQL(sellerColumn, condition string) string {
	return `EXISTS (SELECT 1 FROM promotion_account_status a WHERE a.user_id = ` + sellerColumn +
		` AND (` + condition + `))`
}

func suspendedSQL(nowParam string) string {
	return `(a.status = '` + AccountStatusSuspended + `' AND (a.until IS NULL OR a.until > ` + nowParam + `))`
}

type PostgresAccountStatusRepository struct {
	pool            *pgxpool.Pool
	tombstoneSecret string
}

func NewPostgresAccountStatusRepository(pool *pgxpool.Pool) *PostgresAccountStatusRepository {
	return &PostgresAccountStatusRepository{pool: pool}
}

func (r *PostgresAccountStatusRepository) WithTombstoneSecret(secret string) *PostgresAccountStatusRepository {
	r.tombstoneSecret = secret
	return r
}

func (r *PostgresAccountStatusRepository) Apply(ctx context.Context, userID string, a AccountStatus) error {
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		if err := LockLiveUsers(ctx, tx, r.tombstoneSecret, userID); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `SELECT 1 FROM seller_subscriptions WHERE seller_id = $1 FOR UPDATE`, userID); err != nil {
			return fmt.Errorf("lock subscription: %w", err)
		}
		if _, err := tx.Exec(ctx, `INSERT INTO promotion_account_status (user_id, status, until, changed_at) VALUES ($1, $2, $3, $4)
			ON CONFLICT (user_id) DO UPDATE SET status = EXCLUDED.status, until = EXCLUDED.until, changed_at = EXCLUDED.changed_at
			WHERE promotion_account_status.changed_at < EXCLUDED.changed_at`, userID, a.Status, a.Until, a.ChangedAt); err != nil {
			return fmt.Errorf("store account status: %w", err)
		}
		return nil
	})
	if errors.Is(err, ErrUserErased) {
		return nil
	}
	return err
}

func (t *pgSubscriptionTx) AccountStatus(ctx context.Context) (AccountStatus, error) {
	var a AccountStatus
	err := t.tx.QueryRow(ctx, `SELECT status, until, changed_at FROM promotion_account_status WHERE user_id = $1`, t.sellerID).
		Scan(&a.Status, &a.Until, &a.ChangedAt)
	if err != nil && !errors.Is(err, pgx.ErrNoRows) {
		return AccountStatus{}, fmt.Errorf("read account status: %w", err)
	}
	return a, nil
}

var AccountStatuses = []string{AccountStatusActive, AccountStatusRestricted, AccountStatusSuspended, AccountStatusBanned}
