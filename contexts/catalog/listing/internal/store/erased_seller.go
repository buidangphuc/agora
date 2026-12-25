package store

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
)

var ErrSellerErased = errors.New("seller account was erased")

func sellerHash(sellerID string) string {
	sum := sha256.Sum256([]byte(sellerID))
	return hex.EncodeToString(sum[:])
}

func lockSeller(ctx context.Context, tx pgx.Tx, sellerID string) error {
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtextextended($1, 0))`, "listing-cap:"+sellerID); err != nil {
		return fmt.Errorf("lock seller: %w", err)
	}
	return nil
}

func lockLiveSeller(ctx context.Context, tx pgx.Tx, sellerID string) error {
	if err := lockSeller(ctx, tx, sellerID); err != nil {
		return err
	}
	var erased bool
	if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM erased_sellers WHERE user_hash = $1)`, sellerHash(sellerID)).Scan(&erased); err != nil {
		return fmt.Errorf("look up erased seller: %w", err)
	}
	if erased {
		return ErrSellerErased
	}
	return nil
}

func markSellerErased(ctx context.Context, tx pgx.Tx, sellerID string) error {
	if _, err := tx.Exec(ctx, `INSERT INTO erased_sellers (user_hash) VALUES ($1) ON CONFLICT DO NOTHING`, sellerHash(sellerID)); err != nil {
		return fmt.Errorf("mark erased seller: %w", err)
	}
	return nil
}

func (r *PostgresListingRepository) PurgeErasedSellers(ctx context.Context, before time.Time) (int, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM erased_sellers WHERE erased_at < $1`, before)
	if err != nil {
		return 0, fmt.Errorf("purge erased_sellers: %w", err)
	}
	return int(tag.RowsAffected()), nil
}
