package store

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	"github.com/jackc/pgx/v5"
)

var (
	ErrReviewNotFound = errors.New("review item not found")
	ErrReviewResolved = errors.New("review item already resolved")
)

type ReviewItem struct {
	ID        string
	Question  string
	Answer    string
	Cards     json.RawMessage
	CreatedAt time.Time
}

func (s *Store) ListReviewItems(ctx context.Context, afterTS *time.Time, afterID string, limit int) ([]ReviewItem, error) {
	rows, err := s.pool.Query(ctx, `
SELECT item_id::text, question, answer, cards, created_at
FROM eval_review_items
WHERE status = 'open' AND ($1::timestamptz IS NULL OR (created_at, item_id) > ($1::timestamptz, $2::uuid))
ORDER BY created_at, item_id
LIMIT $3`, afterTS, nullUUID(afterID), limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []ReviewItem
	for rows.Next() {
		var it ReviewItem
		var cards []byte
		if err := rows.Scan(&it.ID, &it.Question, &it.Answer, &cards, &it.CreatedAt); err != nil {
			return nil, err
		}
		it.Cards = cards
		out = append(out, it)
	}
	return out, rows.Err()
}

func nullUUID(s string) any {
	if s == "" {
		return "00000000-0000-0000-0000-000000000000"
	}
	return s
}

func (s *Store) ResolveReviewItem(ctx context.Context, itemID, moderator, verdict, reason string) error {
	tx, err := s.pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()
	var trace, st string
	err = tx.QueryRow(ctx, `SELECT trace_id, status FROM eval_review_items WHERE item_id = $1::uuid FOR UPDATE`, itemID).Scan(&trace, &st)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrReviewNotFound
	}
	if err != nil {
		return err
	}
	if st != "open" {
		return ErrReviewResolved
	}
	if _, err := tx.Exec(ctx, `
INSERT INTO eval_labels (labeler_id, trace_id, criterion, verdict, critique, mode, source)
VALUES ($1, $2, 'moderation', $3, $4, 'covert', 'moderator_review')`, moderator, trace, verdict, reason); err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
UPDATE eval_review_items SET status = 'resolved', verdict = $2, reason = $3, resolved_by = $4, resolved_at = NOW()
WHERE item_id = $1::uuid`, itemID, verdict, reason, moderator); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
