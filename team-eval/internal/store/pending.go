package store

import (
	"context"
	"time"
)

func (s *Store) AddPendingFeedback(ctx context.Context, requestID, principalID, principalHMAC, verdict string, expiresAt time.Time) error {
	_, err := s.pool.Exec(ctx, `
INSERT INTO eval_pending_feedback (request_id, principal_id, principal_hmac, verdict, expires_at)
VALUES ($1, $2, $3, $4, $5)
ON CONFLICT (request_id, principal_id)
DO UPDATE SET verdict = EXCLUDED.verdict, expires_at = EXCLUDED.expires_at, created_at = NOW()`,
		requestID, principalID, principalHMAC, verdict, expiresAt)
	return err
}

func (s *Store) ResolvePendingFeedback(ctx context.Context, now time.Time) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	if _, err := tx.Exec(ctx, `DELETE FROM eval_pending_feedback WHERE expires_at <= $1`, now); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO eval_labels (labeler_id, trace_id, criterion, verdict, mode, source)
SELECT DISTINCT ON (s.trace_id, p.principal_id) p.principal_id, s.trace_id, 'helpful', p.verdict, 'covert', 'buyer_thumb'
FROM eval_pending_feedback p
JOIN eval_trace_snapshots s ON s.request_id = p.request_id AND s.user_hmac = p.principal_hmac AND s.user_hmac <> ''
ORDER BY s.trace_id, p.principal_id
ON CONFLICT (trace_id, labeler_id) WHERE source = 'buyer_thumb'
DO UPDATE SET verdict = EXCLUDED.verdict, created_at = NOW()`); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
DELETE FROM eval_pending_feedback p
USING eval_trace_snapshots s
WHERE s.request_id = p.request_id`); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
