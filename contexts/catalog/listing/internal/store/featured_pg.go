package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

var (
	ErrShopNotFound = errors.New("shop not found")
	ErrFeaturedGone = errors.New("a featured listing is not of the seller")
)

func (r *PostgresListingRepository) ShopOwner(ctx context.Context, shopID string) (string, error) {
	var owner string
	err := r.pool.QueryRow(ctx, `SELECT owner_id FROM shops_copy WHERE shop_id = $1`, shopID).Scan(&owner)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", ErrShopNotFound
	}
	if err != nil {
		return "", fmt.Errorf("find the owner of a shop: %w", err)
	}
	return owner, nil
}

func (r *PostgresListingRepository) SetFeatured(ctx context.Context, shopID, ownerID string, ids []string) error {
	return r.featuredTx(ctx, ownerID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE shops_copy SET featured_set = true WHERE shop_id = $1 AND owner_id = $2`, shopID, ownerID)
		if err != nil {
			return fmt.Errorf("mark featured set: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return ErrShopNotFound
		}
		if _, err := tx.Exec(ctx, `DELETE FROM featured_listings WHERE shop_id = $1`, shopID); err != nil {
			return fmt.Errorf("clear featured listings: %w", err)
		}
		inserted, err := insertFeatured(ctx, tx, shopID, ownerID, ids)
		if err != nil {
			return err
		}
		if inserted != int64(len(ids)) {
			return ErrFeaturedGone
		}
		return nil
	})
}

func (r *PostgresListingRepository) CopyFeatured(ctx context.Context, shopID, ownerID string, ids []string) error {
	return r.featuredTx(ctx, ownerID, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `UPDATE shops_copy SET featured_set = true WHERE shop_id = $1 AND owner_id = $2 AND NOT featured_set`, shopID, ownerID)
		if err != nil {
			return fmt.Errorf("mark featured set: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		_, err = insertFeatured(ctx, tx, shopID, ownerID, ids)
		return err
	})
}

func (r *PostgresListingRepository) FeaturedIDs(ctx context.Context, shopID string, publishedOnly bool) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT f.listing_id FROM featured_listings f JOIN listings l ON l.id = f.listing_id
		WHERE f.shop_id = $1 AND (NOT $2 OR l.status = 'published') ORDER BY f.position`, shopID, publishedOnly)
	if err != nil {
		return nil, fmt.Errorf("list featured listings: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func insertFeatured(ctx context.Context, tx pgx.Tx, shopID, ownerID string, ids []string) (int64, error) {
	tag, err := tx.Exec(ctx, `INSERT INTO featured_listings (shop_id, listing_id, position)
		SELECT $1, l.id, u.position FROM unnest($3::text[]) WITH ORDINALITY AS u(id, position)
		JOIN listings l ON l.id = u.id AND l.seller_id = $2
		ON CONFLICT DO NOTHING`, shopID, ownerID, ids)
	if err != nil {
		return 0, fmt.Errorf("feature listings: %w", err)
	}
	return tag.RowsAffected(), nil
}

func (r *PostgresListingRepository) featuredTx(ctx context.Context, ownerID string, write func(pgx.Tx) error) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return fmt.Errorf("begin tx: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if err := lockLiveSeller(ctx, tx, ownerID); err != nil {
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
