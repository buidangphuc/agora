package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Shop struct {
	ShopID   string
	OwnerID  string
	Status   string
	Province string
	Version  int64
}

func (w *PgTxWriter) ApplyShop(ctx context.Context, s Shop, enqueue EnqueueFn) error {
	return shopTx(ctx, w.pool, s.OwnerID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `INSERT INTO shops_copy (shop_id, owner_id, status, province, version) VALUES ($1, $2, $3, $4, $5)
			ON CONFLICT (shop_id) DO UPDATE SET owner_id = EXCLUDED.owner_id, status = EXCLUDED.status,
				province = EXCLUDED.province, version = EXCLUDED.version
			WHERE shops_copy.version < EXCLUDED.version`, s.ShopID, s.OwnerID, s.Status, s.Province, s.Version)
		if err != nil {
			return fmt.Errorf("copy shop: %w", err)
		}
		for _, table := range []string{"listings", "bundles"} {
			if _, err := tx.Exec(ctx, `UPDATE `+table+` t SET shop_id = c.shop_id FROM shops_copy c
				WHERE c.shop_id = $1 AND c.version <= $2 AND t.seller_id = c.owner_id AND t.shop_id IS NULL`, s.ShopID, s.Version); err != nil {
				return fmt.Errorf("link %s to shop: %w", table, err)
			}
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		_, err = w.settleSeller(ctx, tx, s.OwnerID, enqueue)
		return err
	})
}

func (r *PostgresListingRepository) ShopErased(ctx context.Context, shopID, ownerID string) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockSeller(ctx, tx, ownerID); err != nil {
		return err
	}
	for _, q := range []string{
		`DELETE FROM featured_listings WHERE shop_id = $1`,
		`DELETE FROM shops_copy WHERE shop_id = $1`,
	} {
		if _, err := tx.Exec(ctx, q, shopID); err != nil {
			return fmt.Errorf("delete shop copy: %w", err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func shopTx(ctx context.Context, pool *pgxpool.Pool, ownerID string, write func(pgx.Tx) error) error {
	tx, err := pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockLiveSeller(ctx, tx, ownerID); err != nil {
		if errors.Is(err, ErrSellerErased) {
			return nil
		}
		return err
	}
	if err := write(tx); err != nil {
		return err
	}
	if err := tx.Commit(ctx); err != nil {
		return fmt.Errorf("commit tx: %w", err)
	}
	return nil
}

func (r *PostgresListingRepository) HasShop(ctx context.Context, ownerID string) (bool, error) {
	return hasShop(ctx, r.pool, ownerID)
}

func hasShop(ctx context.Context, q DBTX, ownerID string) (bool, error) {
	var found bool
	if err := q.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM shops_copy WHERE owner_id = $1)`, ownerID).Scan(&found); err != nil {
		return false, fmt.Errorf("look up shop copy: %w", err)
	}
	return found, nil
}
