package duckdb

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/analytics/analytics/internal/warehouse"
)

func TestReviewUnhiddenKeepsTheHistory(t *testing.T) {
	at := time.Date(2026, 12, 25, 9, 0, 0, 0, time.UTC)
	w := openAt(t, "", at)
	defer w.Close()
	created := &warehouse.EngagementFactRecord{EventID: "c1", Fact: warehouse.FactReviewCreated, UserID: "u1", ListingID: "l-1", Rating: 4, ReviewID: "r-1", OccurredAt: at}
	shown := &warehouse.EngagementFactRecord{EventID: "s1", Fact: warehouse.FactReviewUnhidden, ListingID: "l-1", Rating: 3, ReviewID: "r-1", OccurredAt: at.Add(2 * time.Hour)}
	for _, batch := range [][]*warehouse.EngagementFactRecord{{created, hiddenRec("h1", "r-1", "l-1", at.Add(time.Hour)), shown}, {shown}} {
		if err := w.WriteEngagementFacts(context.Background(), batch); err != nil {
			t.Fatal(err)
		}
	}
	if n := count(t, w, "engagement_facts WHERE review_id = 'r-1'"); n != 3 {
		t.Fatalf("rows of the review = %d, want 3", n)
	}
	if n := count(t, w, "engagement_facts WHERE fact = 'review_unhidden' AND listing_id = 'l-1' AND rating IS NULL AND user_id = ''"); n != 1 {
		t.Fatalf("review_unhidden rows = %d, want 1 without rating and user", n)
	}
	if c := factOf(t, w, "c1"); !c.rating.Valid || c.rating.Int64 != 4 {
		t.Fatalf("created rating = %+v, want 4", c.rating)
	}
}
