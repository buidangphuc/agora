package store_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/verification/internal/verification"
)

func queue(t *testing.T, pending int) *verification.VerificationService {
	t.Helper()
	ctx := context.Background()
	pool := migratedPool(t)
	for i := range pending {
		if _, err := pool.Exec(ctx, `
			INSERT INTO kyc_submissions (id, user_id, doc_type, doc_ref, status, created_at)
			VALUES ($1, $1, 'national_id', 'ref', 'PENDING', $2)`, fmt.Sprintf("p-%02d", i), t0.Add(time.Duration((i+1)/2)*time.Second)); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := pool.Exec(ctx, `
		INSERT INTO kyc_submissions (id, user_id, doc_type, doc_ref, status, created_at)
		VALUES ('v-00', 'v', 'national_id', 'ref', 'VERIFIED', $1)`, t0); err != nil {
		t.Fatal(err)
	}
	return verification.NewVerificationService(store.NewPostgresKycRepo(pool))
}

func walk(t *testing.T, svc *verification.VerificationService, size int32) (pages []int, ids []string) {
	t.Helper()
	cursor := ""
	for len(pages) < 10 {
		page, err := svc.List(context.Background(), store.StatusPending, cursor, size)
		if err != nil {
			t.Fatal(err)
		}
		pages = append(pages, len(page.Submissions))
		for _, s := range page.Submissions {
			ids = append(ids, s.ID)
		}
		if cursor = page.NextCursor; cursor == "" {
			return pages, ids
		}
	}
	t.Fatal("cursor never ended")
	return nil, nil
}

func wantIDs(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("p-%02d", i)
	}
	return out
}

func TestPendingQueueIsPagedOldestFirstWithoutGaps(t *testing.T) {
	pages, ids := walk(t, queue(t, 25), 10)
	if !slices.Equal(pages, []int{10, 10, 5}) || !slices.Equal(ids, wantIDs(25)) {
		t.Fatalf("pages = %v ids = %v, want 10/10/5 oldest first", pages, ids)
	}
}

func TestPendingQueueDefaultPageEndsAtTwentyRows(t *testing.T) {
	pages, ids := walk(t, queue(t, 21), 0)
	if !slices.Equal(pages, []int{20, 1}) || !slices.Equal(ids, wantIDs(21)) {
		t.Fatalf("pages = %v ids = %v, want 20 then 1", pages, ids)
	}
}
