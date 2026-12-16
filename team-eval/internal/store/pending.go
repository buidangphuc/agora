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
	_, err := s.pool.Exec(ctx, `
WITH gone AS (
    DELETE FROM eval_pending_feedback p
    WHERE p.expires_at <= $1
       OR EXISTS (SELECT 1 FROM eval_trace_snapshots s WHERE s.request_id = p.request_id)
    RETURNING p.request_id, p.principal_id, p.principal_hmac, p.verdict, p.expires_at
)
INSERT INTO eval_labels (labeler_id, trace_id, criterion, verdict, mode, source)
SELECT DISTINCT ON (s.trace_id, g.principal_id) g.principal_id, s.trace_id, 'helpful', g.verdict, 'covert', 'buyer_thumb'
FROM gone g
JOIN eval_trace_snapshots s ON s.request_id = g.request_id AND s.user_hmac = g.principal_hmac AND s.user_hmac <> ''
WHERE g.expires_at > $1
ORDER BY s.trace_id, g.principal_id
ON CONFLICT (trace_id, labeler_id) WHERE source = 'buyer_thumb'
DO UPDATE SET verdict = EXCLUDED.verdict, created_at = NOW()`, now)
	return err
}
