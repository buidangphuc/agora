package store

import (
	"context"
	"errors"
	"fmt"

	"github.com/jackc/pgx/v5"
)

const (
	PicturesPublic  = "PUBLIC"
	PicturesMoving  = "MOVING"
	PicturesPrivate = "PRIVATE"
)

const unsettledPictures = `picture_location <> CASE WHEN hidden_at IS NULL THEN 'PUBLIC' ELSE 'PRIVATE' END`

type ReviewPictures struct {
	Keys     []string
	Location string
	Hidden   bool
	Shown    []string
}

func (r *PostgresRepository) WithReviewPictures(
	ctx context.Context, reviewID string, move func(ReviewPictures, func(location string) error) error,
) error {
	conn, err := r.pool.Acquire(ctx)
	if err != nil {
		return fmt.Errorf("lock review pictures: %w", err)
	}
	defer conn.Release()
	lock := "review_pictures:" + reviewID
	if _, err := conn.Exec(ctx, `SELECT pg_advisory_lock(hashtext($1))`, lock); err != nil {
		return fmt.Errorf("lock review pictures: %w", err)
	}
	defer func() {
		unlockCtx := context.WithoutCancel(ctx)
		if _, err := conn.Exec(unlockCtx, `SELECT pg_advisory_unlock(hashtext($1))`, lock); err != nil {
			_ = conn.Conn().Close(unlockCtx)
		}
	}()

	var p ReviewPictures
	err = conn.QueryRow(ctx, `SELECT r.media_urls, r.picture_location, r.hidden_at IS NOT NULL,
			ARRAY(SELECT k FROM unnest(r.media_urls) k WHERE EXISTS (
				SELECT 1 FROM reviews o WHERE o.id <> r.id AND o.hidden_at IS NULL AND k = ANY(o.media_urls)))
		FROM reviews r WHERE r.id = $1`, reviewID).Scan(&p.Keys, &p.Location, &p.Hidden, &p.Shown)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("read review pictures: %w", err)
	}
	return move(p, func(location string) error {
		if _, err := conn.Exec(ctx, `UPDATE reviews SET picture_location = $2 WHERE id = $1`, reviewID, location); err != nil {
			return fmt.Errorf("save picture location: %w", err)
		}
		return nil
	})
}

func (r *PostgresRepository) UnsettledReviewPictures(ctx context.Context, afterID string, limit int) ([]string, error) {
	rows, err := r.pool.Query(ctx, `SELECT id FROM reviews WHERE cardinality(media_urls) > 0 AND `+unsettledPictures+`
		AND id > $1 ORDER BY id LIMIT $2`, afterID, limit)
	if err != nil {
		return nil, fmt.Errorf("list unsettled review pictures: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list unsettled review pictures: %w", err)
	}
	return out, nil
}
