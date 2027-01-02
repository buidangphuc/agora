package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
)

const (
	ShopStatusActive    = "active"
	ShopStatusClosed    = "closed"
	ShopStatusSuspended = "suspended"
)

type ShopStatus struct {
	ShopID  string
	OwnerID string
	Status  string
	Version int64
}

type PostgresShopStatusRepository struct {
	pool            *pgxpool.Pool
	tombstoneSecret string
}

func NewPostgresShopStatusRepository(pool *pgxpool.Pool) *PostgresShopStatusRepository {
	return &PostgresShopStatusRepository{pool: pool}
}

func (r *PostgresShopStatusRepository) WithTombstoneSecret(secret string) *PostgresShopStatusRepository {
	r.tombstoneSecret = secret
	return r
}

func (r *PostgresShopStatusRepository) Apply(ctx context.Context, s ShopStatus) error {
	return r.underOwnerLock(ctx, s.OwnerID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `INSERT INTO promotion_shop_status (shop_id, owner_id, status, version) VALUES ($1, $2, $3, $4)
			ON CONFLICT (shop_id) DO UPDATE SET owner_id = EXCLUDED.owner_id, status = EXCLUDED.status, version = EXCLUDED.version
			WHERE promotion_shop_status.version < EXCLUDED.version`, s.ShopID, s.OwnerID, s.Status, s.Version); err != nil {
			return fmt.Errorf("store shop status: %w", err)
		}
		return nil
	})
}

func (r *PostgresShopStatusRepository) Delete(ctx context.Context, shopID, ownerID string) error {
	return r.underOwnerLock(ctx, ownerID, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM promotion_shop_status WHERE shop_id = $1`, shopID); err != nil {
			return fmt.Errorf("delete shop status: %w", err)
		}
		return nil
	})
}

func (r *PostgresShopStatusRepository) underOwnerLock(ctx context.Context, ownerID string, write func(pgx.Tx) error) error {
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		if err := LockLiveUsers(ctx, tx, r.tombstoneSecret, ownerID); err != nil {
			return err
		}
		return write(tx)
	})
	if errors.Is(err, ErrUserErased) {
		return nil
	}
	return err
}

func closedShopSellerSQL(sellerColumn string) string {
	return `EXISTS (SELECT 1 FROM promotion_shop_status s WHERE s.owner_id = ` + sellerColumn +
		` AND s.status IN ('` + ShopStatusClosed + `', '` + ShopStatusSuspended + `'))`
}

var ShopStatuses = []string{ShopStatusActive, ShopStatusClosed, ShopStatusSuspended}
