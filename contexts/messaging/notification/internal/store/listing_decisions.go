package store

import (
	"context"
	"fmt"
	"time"
)

type ListingDecisions struct {
	q Querier
}

func NewListingDecisions(q Querier) *ListingDecisions {
	return &ListingDecisions{q: q}
}

func (s *ListingDecisions) SeeNewer(ctx context.Context, listingID string, decidedAt time.Time) (bool, error) {
	tag, err := s.q.Exec(ctx, `
		INSERT INTO listing_decision_seen (listing_id, decided_at) VALUES ($1, $2)
		ON CONFLICT (listing_id) DO UPDATE SET decided_at = EXCLUDED.decided_at
		WHERE listing_decision_seen.decided_at < EXCLUDED.decided_at`, listingID, decidedAt)
	if err != nil {
		return false, fmt.Errorf("record seen decision: %w", err)
	}
	return tag.RowsAffected() == 1, nil
}

func (s *ListingDecisions) Delete(ctx context.Context, listingID string) error {
	_, err := s.q.Exec(ctx, `DELETE FROM listing_decision_seen WHERE listing_id = $1`, listingID)
	if err != nil {
		return fmt.Errorf("delete seen decision: %w", err)
	}
	return nil
}
