package store_test

import (
	"context"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/community/engagement/internal/store"
)

func viewedFiveThenTheFirstAgain(t *testing.T) *store.PostgresRepository {
	t.Helper()
	pool := testPool(t)
	repo := store.NewPostgresRepository(pool, testOutbox(t, pool))
	for _, id := range []string{"l1", "l2", "l3", "l4", "l5", "l1"} {
		if _, err := repo.RecordView(context.Background(), "user-1", id); err != nil {
			t.Fatal(err)
		}
	}
	return repo
}

func TestPGViewingHistoryPagesAreNewestFirstWithoutGapOrRepeat(t *testing.T) {
	repo := viewedFiveThenTheFirstAgain(t)
	var pages [][]string
	cursor := ""
	for len(pages) < 6 {
		ids, next, total, err := repo.GetRecentlyViewed(context.Background(), "user-1", cursor, 2)
		if err != nil || total != 5 {
			t.Fatalf("page %d: total %d err %v, want 5", len(pages)+1, total, err)
		}
		pages = append(pages, ids)
		if cursor = next; cursor == "" {
			break
		}
	}
	want := [][]string{{"l1", "l5"}, {"l4", "l3"}, {"l2"}}
	if !slices.EqualFunc(pages, want, slices.Equal[[]string]) {
		t.Fatalf("pages = %v, want %v", pages, want)
	}
}

func TestPGAViewingHistoryCursorThatMatchesNothingGivesAnEmptyPage(t *testing.T) {
	repo := viewedFiveThenTheFirstAgain(t)
	for _, cursor := range []string{"garbage", "l3", "2026-13-45T00:00:00Z", "2000-01-01T00:00:00Z"} {
		ids, next, total, err := repo.GetRecentlyViewed(context.Background(), "user-1", cursor, 2)
		if err != nil || len(ids) != 0 || next != "" || total != 5 {
			t.Errorf("cursor %q: ids %v next %q total %d err %v, want an empty last page of 5", cursor, ids, next, total, err)
		}
	}
}
