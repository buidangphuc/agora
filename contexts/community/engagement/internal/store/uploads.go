package store

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
)

var ErrUploadLimit = errors.New("too many open picture uploads")

const (
	UploadPurposeReview   = "REVIEW"
	UploadPurposeEvidence = "DISPUTE_EVIDENCE"
)

type Upload struct {
	Key         string
	UserID      string
	Purpose     string
	ContentType string
	Size        int64
	CreatedAt   time.Time
	ExpiresAt   time.Time
}

type ExpiredUpload struct {
	Key           string
	Purpose       string
	Attached      bool
	Unsettled     bool
	PrivateReview string
}

type UploadRepository interface {
	CreateUpload(ctx context.Context, u Upload, limit int) error
	Uploads(ctx context.Context, userID, purpose string, keys []string) (map[string]Upload, error)
	PicturesToErase(ctx context.Context, userID string) (evidence, review []string, err error)
	ExpiredUploads(ctx context.Context, before time.Time, afterKey string, limit int) ([]ExpiredUpload, error)
	DeleteUpload(ctx context.Context, key string) error
	WithReviewPictures(ctx context.Context, reviewID string, move func(ReviewPictures, func(location string) error) error) error
	UnsettledReviewPictures(ctx context.Context, afterID string, limit int) ([]string, error)
}

func (r *PostgresRepository) CreateUpload(ctx context.Context, u Upload, limit int) error {
	return postgres.WithTx(ctx, r.pool, func(tx pgx.Tx) error {
		if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "picture_uploads:"+u.UserID); err != nil {
			return fmt.Errorf("lock picture uploads: %w", err)
		}
		var open int
		if err := tx.QueryRow(ctx, `SELECT count(*) FROM picture_uploads u WHERE user_id = $1
			AND NOT EXISTS (SELECT 1 FROM reviews r WHERE r.user_id = $1 AND r.media_urls @> ARRAY[u.object_key::text])
			AND NOT EXISTS (SELECT 1 FROM disputes d WHERE d.claimant_id = $1 AND u.object_key = ANY(d.evidence_urls))`, u.UserID).Scan(&open); err != nil {
			return fmt.Errorf("count picture uploads: %w", err)
		}
		if open >= limit {
			return ErrUploadLimit
		}
		if _, err := tx.Exec(ctx, `INSERT INTO picture_uploads (object_key, user_id, purpose, content_type, size_bytes, created_at, expires_at)
			VALUES ($1, $2, $3, $4, $5, $6, $7)`, u.Key, u.UserID, u.Purpose, u.ContentType, u.Size, u.CreatedAt, u.ExpiresAt); err != nil {
			return fmt.Errorf("insert picture upload: %w", err)
		}
		return nil
	})
}

func (r *PostgresRepository) Uploads(ctx context.Context, userID, purpose string, keys []string) (map[string]Upload, error) {
	rows, err := r.pool.Query(ctx, `SELECT object_key, content_type, size_bytes, expires_at FROM picture_uploads
		WHERE object_key = ANY($1) AND user_id = $2 AND purpose = $3`, keys, userID, purpose)
	if err != nil {
		return nil, fmt.Errorf("list picture uploads: %w", err)
	}
	defer rows.Close()
	out := map[string]Upload{}
	for rows.Next() {
		u := Upload{UserID: userID, Purpose: purpose}
		if err := rows.Scan(&u.Key, &u.ContentType, &u.Size, &u.ExpiresAt); err != nil {
			return nil, fmt.Errorf("scan picture upload: %w", err)
		}
		out[u.Key] = u
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("list picture uploads: %w", err)
	}
	return out, nil
}

func (r *PostgresRepository) PicturesToErase(ctx context.Context, userID string) ([]string, []string, error) {
	evidence, err := r.keys(ctx, `SELECT unnest(evidence_urls) FROM disputes WHERE claimant_id = $1
		UNION SELECT object_key FROM picture_uploads WHERE user_id = $1 AND purpose = 'DISPUTE_EVIDENCE'`, userID)
	if err != nil {
		return nil, nil, err
	}
	review, err := r.keys(ctx, `SELECT object_key FROM picture_uploads u WHERE user_id = $1 AND purpose = 'REVIEW'
		AND NOT EXISTS (SELECT 1 FROM reviews WHERE media_urls @> ARRAY[u.object_key::text])`, userID)
	if err != nil {
		return nil, nil, err
	}
	return evidence, review, nil
}

func (r *PostgresRepository) ExpiredUploads(ctx context.Context, before time.Time, afterKey string, limit int) ([]ExpiredUpload, error) {
	rows, err := r.pool.Query(ctx, `SELECT object_key, purpose,
			EXISTS (SELECT 1 FROM reviews WHERE media_urls @> ARRAY[u.object_key::text])
			OR EXISTS (SELECT 1 FROM disputes WHERE u.object_key = ANY(evidence_urls)),
			EXISTS (SELECT 1 FROM reviews WHERE media_urls @> ARRAY[u.object_key::text] AND `+unsettledPictures+`),
			COALESCE((SELECT CASE WHEN bool_and(picture_location = 'PRIVATE') THEN min(id) END
				FROM reviews WHERE media_urls @> ARRAY[u.object_key::text]), '')
		FROM picture_uploads u WHERE expires_at < $1 AND object_key > $2 ORDER BY object_key LIMIT $3`, before, afterKey, limit)
	if err != nil {
		return nil, fmt.Errorf("list expired picture uploads: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowToStructByPos[ExpiredUpload])
	if err != nil {
		return nil, fmt.Errorf("list expired picture uploads: %w", err)
	}
	return out, nil
}

func (r *PostgresRepository) DeleteUpload(ctx context.Context, key string) error {
	if _, err := r.pool.Exec(ctx, `DELETE FROM picture_uploads WHERE object_key = $1`, key); err != nil {
		return fmt.Errorf("delete picture upload: %w", err)
	}
	return nil
}

func (r *PostgresRepository) keys(ctx context.Context, query, userID string) ([]string, error) {
	rows, err := r.pool.Query(ctx, query, userID)
	if err != nil {
		return nil, fmt.Errorf("list picture keys: %w", err)
	}
	out, err := pgx.CollectRows(rows, pgx.RowTo[string])
	if err != nil {
		return nil, fmt.Errorf("list picture keys: %w", err)
	}
	return out, nil
}

var _ UploadRepository = (*PostgresRepository)(nil)
