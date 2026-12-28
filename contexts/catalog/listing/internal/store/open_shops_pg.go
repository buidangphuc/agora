package store

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"
)

func (r *PostgresListingRepository) SellersAfter(ctx context.Context, after string, limit int) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT seller_id FROM (
			(SELECT DISTINCT seller_id FROM listings WHERE seller_id > $1 ORDER BY seller_id LIMIT $2)
			UNION (SELECT DISTINCT seller_id FROM bundles WHERE seller_id > $1 ORDER BY seller_id LIMIT $2)
			UNION (SELECT seller_id FROM storefronts WHERE seller_id > $1 ORDER BY seller_id LIMIT $2)
		) owners ORDER BY seller_id LIMIT $2`, after, limit)
	if err != nil {
		return nil, fmt.Errorf("list sellers: %w", err)
	}
	return pgx.CollectRows(rows, pgx.RowTo[string])
}

func (r *PostgresListingRepository) SellerErased(ctx context.Context, sellerID string) (bool, error) {
	var erased bool
	if err := r.pool.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM erased_sellers WHERE user_hash = $1)`, sellerHash(sellerID)).Scan(&erased); err != nil {
		return false, fmt.Errorf("look up erased seller: %w", err)
	}
	return erased, nil
}

func (r *PostgresListingRepository) WithoutShop(ctx context.Context) (listings, bundles int, err error) {
	if err := r.pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM listings WHERE shop_id IS NULL),
		(SELECT count(*) FROM bundles WHERE shop_id IS NULL)`).Scan(&listings, &bundles); err != nil {
		return 0, 0, fmt.Errorf("count products without a shop: %w", err)
	}
	return listings, bundles, nil
}
