package store

import (
	"context"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrGrantInvalid    = errors.New("upload grant invalid or already used")
	ErrGrantExpired    = errors.New("upload grant expired")
	ErrGrantCapReached = errors.New("too many open upload grants")
)

type Grant struct {
	ObjectKey   string
	UserID      string
	ContentType string
	SizeBytes   int64
	IssuedAt    time.Time
	ExpiresAt   time.Time
	UsedAt      *time.Time
	ETag        string
}

type Document struct {
	SubmissionID string
	Index        int
	ObjectKey    string
	ContentType  string
	SizeBytes    int64
	ETag         string
	DeletedAt    *time.Time
}

type DocumentRepository interface {
	CreateGrant(ctx context.Context, g *Grant, limit int, now time.Time) error
	GetGrant(ctx context.Context, key string) (*Grant, error)
	SubmitWithDocuments(ctx context.Context, s *Submission, keys []string, now time.Time, verify func([]Grant) error) (*Submission, error)
	ListDocuments(ctx context.Context, submissionID string) ([]Document, error)
}

func (r *PostgresKycRepo) CreateGrant(ctx context.Context, g *Grant, limit int, now time.Time) error {
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "kyc_grants:"+g.UserID); err != nil {
		return err
	}
	var open int
	if err := tx.QueryRow(ctx, `
		SELECT count(*) FROM kyc_upload_grants
		WHERE user_id = $1 AND used_at IS NULL AND expires_at > $2`, g.UserID, now).Scan(&open); err != nil {
		return err
	}
	if open >= limit {
		return ErrGrantCapReached
	}
	if _, err := tx.Exec(ctx, `
		INSERT INTO kyc_upload_grants (object_key, user_id, content_type, size_bytes, issued_at, expires_at)
		VALUES ($1, $2, $3, $4, $5, $6)`,
		g.ObjectKey, g.UserID, g.ContentType, g.SizeBytes, g.IssuedAt, g.ExpiresAt); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (r *PostgresKycRepo) GetGrant(ctx context.Context, key string) (*Grant, error) {
	var g Grant
	err := r.pool.QueryRow(ctx, `
		SELECT object_key, user_id, content_type, size_bytes, issued_at, expires_at, used_at
		FROM kyc_upload_grants WHERE object_key = $1`, key).
		Scan(&g.ObjectKey, &g.UserID, &g.ContentType, &g.SizeBytes, &g.IssuedAt, &g.ExpiresAt, &g.UsedAt)
	if errors.Is(err, pgx.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	return &g, nil
}

func (r *PostgresKycRepo) ListDocuments(ctx context.Context, submissionID string) ([]Document, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT submission_id, doc_index, object_key, content_type, size_bytes, etag, deleted_at
		FROM kyc_documents WHERE submission_id = $1 ORDER BY doc_index`, submissionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Document
	for rows.Next() {
		var d Document
		if err := rows.Scan(&d.SubmissionID, &d.Index, &d.ObjectKey, &d.ContentType, &d.SizeBytes, &d.ETag, &d.DeletedAt); err != nil {
			return nil, err
		}
		out = append(out, d)
	}
	return out, rows.Err()
}

func (r *PostgresKycRepo) ListAbandonedGrants(ctx context.Context, expiredBefore time.Time, afterKey string, limit int) ([]Grant, error) {
	rows, err := r.pool.Query(ctx, `
		SELECT object_key, user_id, content_type, size_bytes, issued_at, expires_at, used_at
		FROM kyc_upload_grants
		WHERE used_at IS NULL AND expires_at < $1 AND object_key > $2
		ORDER BY object_key
		LIMIT $3`, expiredBefore, afterKey, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var grants []Grant
	for rows.Next() {
		var g Grant
		if err := rows.Scan(&g.ObjectKey, &g.UserID, &g.ContentType, &g.SizeBytes, &g.IssuedAt, &g.ExpiresAt, &g.UsedAt); err != nil {
			return nil, err
		}
		grants = append(grants, g)
	}
	return grants, rows.Err()
}

func (r *PostgresKycRepo) DeleteAbandonedGrant(ctx context.Context, key string) (bool, error) {
	tag, err := r.pool.Exec(ctx, `DELETE FROM kyc_upload_grants WHERE object_key = $1 AND used_at IS NULL`, key)
	if err != nil {
		return false, err
	}
	return tag.RowsAffected() > 0, nil
}
