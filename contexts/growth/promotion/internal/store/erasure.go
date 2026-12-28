package store

import (
	"context"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
)

type PostgresErasureRepository struct {
	pool            *pgxpool.Pool
	tombstoneSecret string
}

func NewPostgresErasureRepository(pool *pgxpool.Pool) *PostgresErasureRepository {
	return &PostgresErasureRepository{pool: pool}
}

func (r *PostgresErasureRepository) WithTombstoneSecret(secret string) *PostgresErasureRepository {
	r.tombstoneSecret = secret
	return r
}

func (r *PostgresErasureRepository) EraseUser(ctx context.Context, userID string, at time.Time) error {
	return postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		if err := rememberErasedUser(ctx, tx, r.tombstoneSecret, userID, at); err != nil {
			return err
		}
		if _, err := tx.Exec(ctx, `DELETE FROM promotion_account_status WHERE user_id = $1`, userID); err != nil {
			return fmt.Errorf("delete account status: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM promotion_shop_status WHERE owner_id = $1`, userID); err != nil {
			return fmt.Errorf("delete shop status: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM new_user_voucher_state WHERE user_id = $1`, userID); err != nil {
			return fmt.Errorf("delete voucher state: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM xu_accounts WHERE user_id = $1`, userID); err != nil {
			return fmt.Errorf("delete xu account: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE xu_holds SET user_id = '' WHERE user_id = $1`, userID); err != nil {
			return fmt.Errorf("empty the user of the xu holds: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE flash_sale_holds SET buyer_id = '' WHERE buyer_id = $1`, userID); err != nil {
			return fmt.Errorf("empty the buyer of the flash holds: %w", err)
		}
		if _, err := tx.Exec(ctx, `DELETE FROM voucher_saves WHERE user_id = $1`, userID); err != nil {
			return fmt.Errorf("delete voucher saves: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE vouchers SET active = false, deactivated_at = COALESCE(deactivated_at, $2), updated_at = now()
			WHERE (owner_user_id = $1 OR seller_id = $1) AND (active OR deactivated_at IS NULL)`, userID, at); err != nil {
			return fmt.Errorf("deactivate vouchers: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE flash_sale_campaigns SET cancelled_at = $2, updated_at = $2
			WHERE seller_id = $1 AND cancelled_at IS NULL AND (ends_at IS NULL OR ends_at > $2)`, userID, at); err != nil {
			return fmt.Errorf("cancel flash sales: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE seller_subscriptions
			SET plan_id = $2, status = CASE WHEN status = $3 THEN $4 ELSE status END, auto_renew = false, pending_plan_id = NULL
			WHERE seller_id = $1 AND (status = $3 OR auto_renew OR pending_plan_id IS NOT NULL)`,
			userID, FreePlan().ID, SubscriptionStatusActive, SubscriptionStatusCancelled); err != nil {
			return fmt.Errorf("end subscription: %w", err)
		}
		if _, err := tx.Exec(ctx, `UPDATE ad_campaigns SET status = $2 WHERE seller_id = $1 AND status IN ($3, $4, $5)`,
			userID, AdCampaignStatusEnded, AdCampaignStatusActive, AdCampaignStatusPaused, AdCampaignStatusPausedBudget); err != nil {
			return fmt.Errorf("end ad campaigns: %w", err)
		}
		return nil
	})
}
