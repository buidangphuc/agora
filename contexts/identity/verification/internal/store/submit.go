package store

import (
	"context"
	"fmt"
	"slices"
	"time"

	"github.com/jackc/pgx/v5"
)

type submitTx struct {
	tx     pgx.Tx
	keys   []string
	sorted []string
	now    time.Time
	verify func([]Grant) error

	locked map[string]Grant
	grants []Grant
	sub    Submission
}

type submitStep struct {
	name string
	run  func(*submitTx, context.Context) error
}

var submitSteps = []submitStep{
	{"lock_grants", (*submitTx).lockGrants},
	{"check_grants", (*submitTx).checkGrants},
	{"verify_objects", (*submitTx).verifyObjects},
	{"lock_user", (*submitTx).lockUser},
	{"insert_submission", (*submitTx).insertSubmission},
	{"supersede_previous", (*submitTx).supersedePrevious},
	{"insert_documents", (*submitTx).insertDocuments},
	{"use_grants", (*submitTx).useGrants},
}

func (r *PostgresKycRepo) SubmitWithDocuments(ctx context.Context, s *Submission, keys []string, now time.Time, verify func([]Grant) error) (*Submission, error) {
	if len(keys) == 0 {
		return nil, ErrGrantInvalid
	}
	sorted := slices.Clone(keys)
	slices.Sort(sorted)
	if len(slices.Compact(slices.Clone(sorted))) != len(sorted) {
		return nil, ErrGrantInvalid
	}
	tx, err := r.pool.Begin(ctx)
	if err != nil {
		return nil, fmt.Errorf("begin kyc submit: %w", err)
	}
	defer func() { _ = tx.Rollback(ctx) }()

	t := &submitTx{tx: tx, keys: keys, sorted: sorted, now: now, verify: verify, sub: *s}
	for _, step := range submitSteps {
		if err := step.run(t, ctx); err != nil {
			return nil, fmt.Errorf("kyc submit step %s: %w", step.name, err)
		}
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, fmt.Errorf("commit kyc submit: %w", err)
	}
	return clone(&t.sub), nil
}

func (t *submitTx) lockGrants(ctx context.Context) error {
	rows, err := t.tx.Query(ctx, `
		SELECT object_key, user_id, content_type, size_bytes, issued_at, expires_at, used_at
		FROM kyc_upload_grants WHERE object_key = ANY($1)
		ORDER BY object_key FOR UPDATE`, t.sorted)
	if err != nil {
		return err
	}
	defer rows.Close()
	t.locked = map[string]Grant{}
	for rows.Next() {
		var g Grant
		if err := rows.Scan(&g.ObjectKey, &g.UserID, &g.ContentType, &g.SizeBytes, &g.IssuedAt, &g.ExpiresAt, &g.UsedAt); err != nil {
			return err
		}
		t.locked[g.ObjectKey] = g
	}
	return rows.Err()
}

func (t *submitTx) checkGrants(context.Context) error {
	expired := false
	for _, k := range t.keys {
		g, ok := t.locked[k]
		if !ok || g.UserID != t.sub.UserID || g.UsedAt != nil {
			return ErrGrantInvalid
		}
		expired = expired || !g.ExpiresAt.After(t.now)
		t.grants = append(t.grants, g)
	}
	if expired {
		return ErrGrantExpired
	}
	return nil
}

func (t *submitTx) verifyObjects(context.Context) error {
	if t.verify == nil {
		return nil
	}
	return t.verify(t.grants)
}

func (t *submitTx) lockUser(ctx context.Context) error {
	_, err := t.tx.Exec(ctx, `SELECT pg_advisory_xact_lock(hashtext($1))`, "kyc_submit:"+t.sub.UserID)
	return err
}

func (t *submitTx) insertSubmission(ctx context.Context) error {
	t.sub.DocRef = t.keys[0]
	return t.tx.QueryRow(ctx, `
		INSERT INTO kyc_submissions (id, user_id, doc_type, doc_ref, status, created_at)
		VALUES ($1, $2, $3, $4, $5, clock_timestamp())
		RETURNING created_at`, t.sub.ID, t.sub.UserID, t.sub.DocType, t.sub.DocRef, string(t.sub.Status)).Scan(&t.sub.CreatedAt)
}

func (t *submitTx) supersedePrevious(ctx context.Context) error {
	_, err := t.tx.Exec(ctx, `
		UPDATE kyc_submissions SET superseded_at = $3
		WHERE user_id = $1 AND id <> $2 AND superseded_at IS NULL`, t.sub.UserID, t.sub.ID, t.now)
	return err
}

func (t *submitTx) insertDocuments(ctx context.Context) error {
	for i, g := range t.grants {
		if _, err := t.tx.Exec(ctx, `
			INSERT INTO kyc_documents (submission_id, doc_index, object_key, content_type, size_bytes, etag)
			VALUES ($1, $2, $3, $4, $5, $6)`, t.sub.ID, i, g.ObjectKey, g.ContentType, g.SizeBytes, g.ETag); err != nil {
			return err
		}
	}
	return nil
}

func (t *submitTx) useGrants(ctx context.Context) error {
	_, err := t.tx.Exec(ctx, `UPDATE kyc_upload_grants SET used_at = $2 WHERE object_key = ANY($1)`, t.sorted, t.now)
	return err
}
