package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/pagination"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
)

// ── Seller follow graph (F1) ──

func (r *PostgresRepository) Follow(ctx context.Context, userID, sellerID string) (bool, error) {
	var added bool
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`INSERT INTO follows (user_id, seller_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			userID, sellerID)
		if err != nil {
			return fmt.Errorf("follow: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		if err := enqueueFact(ctx, r.outbox, tx, aggregateSeller, sellerID, &engagementv1.SellerFollowed{UserId: userID, SellerId: sellerID}); err != nil {
			return err
		}
		added = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return added, nil
}

func (r *PostgresRepository) Unfollow(ctx context.Context, userID, sellerID string) (bool, error) {
	var removed bool
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM follows WHERE user_id = $1 AND seller_id = $2`, userID, sellerID)
		if err != nil {
			return fmt.Errorf("unfollow: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		if err := enqueueFact(ctx, r.outbox, tx, aggregateSeller, sellerID, &engagementv1.SellerUnfollowed{UserId: userID, SellerId: sellerID}); err != nil {
			return err
		}
		removed = true
		return nil
	})
	if err != nil {
		return false, err
	}
	return removed, nil
}

func (r *PostgresRepository) IsFollowing(ctx context.Context, userID, sellerID string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM follows WHERE user_id = $1 AND seller_id = $2)`,
		userID, sellerID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("is following: %w", err)
	}
	return exists, nil
}

func (r *PostgresRepository) ListFollowedSellers(ctx context.Context, userID, cursor string, pageSize int32) ([]string, string, int64, error) {
	limit := pagination.Clamp(int(pageSize), DefaultPageSize, MaxPageSize)
	rows, err := r.pool.Query(ctx,
		`SELECT seller_id FROM follows
		 WHERE user_id = $1 AND ($2 = '' OR seller_id > $2)
		 ORDER BY seller_id LIMIT $3`,
		userID, cursor, limit+1)
	if err != nil {
		return nil, "", 0, fmt.Errorf("list followed sellers: %w", err)
	}
	defer rows.Close()

	ids := make([]string, 0, limit)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, "", 0, fmt.Errorf("scan followed seller: %w", err)
		}
		ids = append(ids, id)
	}
	if err := rows.Err(); err != nil {
		return nil, "", 0, err
	}

	var next string
	if len(ids) > limit {
		ids = ids[:limit]
		next = ids[len(ids)-1]
	}

	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM follows WHERE user_id = $1`, userID).Scan(&total); err != nil {
		return nil, "", 0, fmt.Errorf("count followed sellers: %w", err)
	}
	return ids, next, total, nil
}

func (r *PostgresRepository) ListFollowedListings(ctx context.Context, userID, cursor string, pageSize int32) ([]string, string, int64, error) {
	limit := pagination.Clamp(int(pageSize), DefaultPageSize, MaxPageSize)
	curAt, curID, hasCur, err := ParseFeedCursor(cursor)
	if err != nil {
		return nil, "", 0, err
	}
	// Newest first, keyset on (created_at, listing_id). A listing has a single
	// owner row (UpsertSellerListing), so no DISTINCT is needed.
	rows, err := r.pool.Query(ctx,
		`SELECT sl.listing_id, sl.created_at FROM follows f
		 JOIN seller_listings sl ON sl.seller_id = f.seller_id
		 WHERE f.user_id = $1
		   AND (NOT $2::boolean OR (sl.created_at, sl.listing_id) < ($3::timestamptz, $4::text))
		 ORDER BY sl.created_at DESC, sl.listing_id DESC LIMIT $5`,
		userID, hasCur, curAt, curID, limit+1)
	if err != nil {
		return nil, "", 0, fmt.Errorf("list followed listings: %w", err)
	}
	defer rows.Close()

	ids := make([]string, 0, limit)
	ats := make([]time.Time, 0, limit)
	for rows.Next() {
		var (
			id string
			at time.Time
		)
		if err := rows.Scan(&id, &at); err != nil {
			return nil, "", 0, fmt.Errorf("scan followed listing: %w", err)
		}
		ids = append(ids, id)
		ats = append(ats, at)
	}
	if err := rows.Err(); err != nil {
		return nil, "", 0, err
	}

	var next string
	if len(ids) > limit {
		ids = ids[:limit]
		next = FeedCursor(ats[limit-1], ids[limit-1])
	}

	var total int64
	if err := r.pool.QueryRow(ctx,
		`SELECT count(*) FROM follows f
		 JOIN seller_listings sl ON sl.seller_id = f.seller_id
		 WHERE f.user_id = $1`,
		userID).Scan(&total); err != nil {
		return nil, "", 0, fmt.Errorf("count followed listings: %w", err)
	}
	return ids, next, total, nil
}

func (r *PostgresRepository) IndexSellerListing(ctx context.Context, sellerID, listingID string) error {
	return r.UpsertSellerListing(ctx, sellerID, listingID, time.Now())
}

func (r *PostgresRepository) UpsertSellerListing(ctx context.Context, sellerID, listingID string, at time.Time) error {
	return r.applyListingEvent(ctx, listingID, at, func(tx pgx.Tx) error {
		// One owner per listing: drop any row under a different seller.
		if _, err := tx.Exec(ctx,
			`DELETE FROM seller_listings WHERE listing_id = $1 AND seller_id <> $2`,
			listingID, sellerID); err != nil {
			return fmt.Errorf("upsert seller listing (reassign): %w", err)
		}
		createdAt := at
		if at.IsZero() {
			createdAt = time.Now()
		}
		// DO NOTHING keeps the first created_at, so redelivery and later UPDATED
		// events never reorder the feed.
		if _, err := tx.Exec(ctx,
			`INSERT INTO seller_listings (seller_id, listing_id, created_at) VALUES ($1, $2, $3)
			 ON CONFLICT DO NOTHING`,
			sellerID, listingID, createdAt.UTC()); err != nil {
			return fmt.Errorf("upsert seller listing: %w", err)
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO listing_owners (listing_id, seller_id) VALUES ($1, $2)
			 ON CONFLICT (listing_id) DO UPDATE SET seller_id = EXCLUDED.seller_id`,
			listingID, sellerID); err != nil {
			return fmt.Errorf("record listing owner: %w", err)
		}
		return nil
	})
}

func (r *PostgresRepository) RemoveSellerListing(ctx context.Context, listingID string, at time.Time) error {
	return r.applyListingEvent(ctx, listingID, at, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `DELETE FROM seller_listings WHERE listing_id = $1`, listingID); err != nil {
			return fmt.Errorf("remove seller listing: %w", err)
		}
		return nil
	})
}

// applyListingEvent runs change unless a later event of the listing was applied
// before, and stores the time of the event with it. The row lock of the upsert
// puts parallel events of one listing in line. An event without a time (zero at)
// counts only while no time is stored, and stores none.
func (r *PostgresRepository) applyListingEvent(ctx context.Context, listingID string, at time.Time, change func(tx pgx.Tx) error) error {
	return postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		if at.IsZero() {
			var known bool
			if err := tx.QueryRow(ctx, `SELECT EXISTS (SELECT 1 FROM seller_listing_events WHERE listing_id = $1)`, listingID).Scan(&known); err != nil {
				return fmt.Errorf("read listing event time: %w", err)
			}
			if known {
				return nil
			}
			return change(tx)
		}
		tag, err := tx.Exec(ctx,
			`INSERT INTO seller_listing_events AS e (listing_id, last_event_at) VALUES ($1, $2)
			 ON CONFLICT (listing_id) DO UPDATE SET last_event_at = excluded.last_event_at
			 WHERE e.last_event_at <= excluded.last_event_at`, listingID, at.UTC())
		if err != nil {
			return fmt.Errorf("store listing event time: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		return change(tx)
	})
}

func (r *PostgresRepository) ListingSeller(ctx context.Context, listingID string) (string, bool, error) {
	var sellerID string
	err := r.pool.QueryRow(ctx,
		`SELECT seller_id FROM seller_listings WHERE listing_id = $1 LIMIT 1`, listingID).Scan(&sellerID)
	if errors.Is(err, pgx.ErrNoRows) {
		return "", false, nil
	}
	if err != nil {
		return "", false, fmt.Errorf("listing seller: %w", err)
	}
	return sellerID, true, nil
}
