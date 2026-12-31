package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/pagination"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
)

// PostgresRepository is the production store (engagement_db, Rule 3).
type PostgresRepository struct {
	pool   *pgxpool.Pool
	outbox *outbox.Store
}

func NewPostgresRepository(pool *pgxpool.Pool, ob *outbox.Store) *PostgresRepository {
	return &PostgresRepository{pool: pool, outbox: ob}
}

func (r *PostgresRepository) AddFavorite(ctx context.Context, userID, listingID string) (bool, error) {
	var added bool
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx,
			`INSERT INTO favorites (user_id, listing_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`,
			userID, listingID)
		if err != nil {
			return fmt.Errorf("add favorite: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil // already favorited: no state change, no fact
		}
		if _, err := tx.Exec(ctx,
			`INSERT INTO listing_stats (listing_id, favorite_count) VALUES ($1, 1)
			 ON CONFLICT (listing_id) DO UPDATE SET favorite_count = listing_stats.favorite_count + 1`,
			listingID); err != nil {
			return fmt.Errorf("bump favorite_count: %w", err)
		}
		if err := enqueueFact(ctx, r.outbox, tx, aggregateListing, listingID, &engagementv1.FavoriteAdded{UserId: userID, ListingId: listingID}); err != nil {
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

func (r *PostgresRepository) RemoveFavorite(ctx context.Context, userID, listingID string) (bool, error) {
	var removed bool
	err := postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		tag, err := tx.Exec(ctx, `DELETE FROM favorites WHERE user_id = $1 AND listing_id = $2`, userID, listingID)
		if err != nil {
			return fmt.Errorf("remove favorite: %w", err)
		}
		if tag.RowsAffected() == 0 {
			return nil
		}
		if _, err := tx.Exec(ctx,
			`UPDATE listing_stats SET favorite_count = GREATEST(favorite_count - 1, 0) WHERE listing_id = $1`,
			listingID); err != nil {
			return fmt.Errorf("drop favorite_count: %w", err)
		}
		if err := enqueueFact(ctx, r.outbox, tx, aggregateListing, listingID, &engagementv1.FavoriteRemoved{UserId: userID, ListingId: listingID}); err != nil {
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

func (r *PostgresRepository) IsFavorite(ctx context.Context, userID, listingID string) (bool, error) {
	var exists bool
	err := r.pool.QueryRow(ctx,
		`SELECT EXISTS(SELECT 1 FROM favorites WHERE user_id = $1 AND listing_id = $2)`,
		userID, listingID).Scan(&exists)
	if err != nil {
		return false, fmt.Errorf("is favorite: %w", err)
	}
	return exists, nil
}

func (r *PostgresRepository) ListFavorites(ctx context.Context, userID, cursor string, pageSize int32) ([]string, string, int64, error) {
	limit := pagination.Clamp(int(pageSize), DefaultPageSize, MaxPageSize)
	rows, err := r.pool.Query(ctx,
		`SELECT listing_id FROM favorites
		 WHERE user_id = $1 AND ($2 = '' OR listing_id > $2)
		 ORDER BY listing_id LIMIT $3`,
		userID, cursor, limit+1)
	if err != nil {
		return nil, "", 0, fmt.Errorf("list favorites: %w", err)
	}
	defer rows.Close()

	ids := make([]string, 0, limit)
	for rows.Next() {
		var id string
		if err := rows.Scan(&id); err != nil {
			return nil, "", 0, fmt.Errorf("scan favorite: %w", err)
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
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM favorites WHERE user_id = $1`, userID).Scan(&total); err != nil {
		return nil, "", 0, fmt.Errorf("count favorites: %w", err)
	}
	return ids, next, total, nil
}

func (r *PostgresRepository) RecordView(ctx context.Context, userID, listingID string) (int64, error) {
	var count int64
	err := r.pool.QueryRow(ctx,
		`INSERT INTO listing_stats (listing_id, view_count) VALUES ($1, 1)
		 ON CONFLICT (listing_id) DO UPDATE SET view_count = listing_stats.view_count + 1
		 RETURNING view_count`,
		listingID).Scan(&count)
	if err != nil {
		return 0, fmt.Errorf("record view: %w", err)
	}
	// Authenticated views also land in the caller's recently-viewed history:
	// upsert dedups on (user_id, listing_id) and bumps viewed_at to now().
	// Anonymous callers (empty userID) only touch the aggregate counter.
	if userID != "" {
		if _, err := r.pool.Exec(ctx,
			`INSERT INTO view_history (user_id, listing_id, viewed_at) VALUES ($1, $2, now())
			 ON CONFLICT (user_id, listing_id) DO UPDATE SET viewed_at = now()`,
			userID, listingID); err != nil {
			return count, fmt.Errorf("record view history: %w", err)
		}
	}
	return count, nil
}

func (r *PostgresRepository) GetRecentlyViewed(ctx context.Context, userID, cursor string, pageSize int32) ([]string, string, int64, error) {
	if userID == "" {
		return []string{}, "", 0, nil
	}
	limit := pagination.Clamp(int(pageSize), DefaultPageSize, MaxPageSize)
	before, cursorErr := time.Parse(time.RFC3339Nano, cursor)
	rows, err := r.pool.Query(ctx,
		`SELECT listing_id, viewed_at FROM view_history
		 WHERE user_id = $1 AND ($2 OR ($3 AND viewed_at < $4))
		 ORDER BY viewed_at DESC LIMIT $5`,
		userID, cursor == "", cursorErr == nil, before, limit+1)
	if err != nil {
		return nil, "", 0, fmt.Errorf("recently viewed: %w", err)
	}
	defer rows.Close()

	ids := make([]string, 0, limit)
	viewedAts := make([]time.Time, 0, limit)
	for rows.Next() {
		var (
			id       string
			viewedAt time.Time
		)
		if err := rows.Scan(&id, &viewedAt); err != nil {
			return nil, "", 0, fmt.Errorf("scan recently viewed: %w", err)
		}
		ids = append(ids, id)
		viewedAts = append(viewedAts, viewedAt)
	}
	if err := rows.Err(); err != nil {
		return nil, "", 0, err
	}

	var next string
	if len(ids) > limit {
		ids = ids[:limit]
		next = viewedAts[limit-1].UTC().Format(time.RFC3339Nano)
	}

	var total int64
	if err := r.pool.QueryRow(ctx, `SELECT count(*) FROM view_history WHERE user_id = $1`, userID).Scan(&total); err != nil {
		return nil, "", 0, fmt.Errorf("count recently viewed: %w", err)
	}
	return ids, next, total, nil
}

func (r *PostgresRepository) GetStats(ctx context.Context, listingID string) (Stats, error) {
	var s Stats
	err := r.pool.QueryRow(ctx,
		`SELECT view_count, favorite_count FROM listing_stats WHERE listing_id = $1`,
		listingID).Scan(&s.ViewCount, &s.FavoriteCount)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return Stats{}, nil // no activity yet
		}
		return Stats{}, fmt.Errorf("get stats: %w", err)
	}
	return s, nil
}

var _ Repository = (*PostgresRepository)(nil)
