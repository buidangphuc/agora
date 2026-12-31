package store_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
)

type listReader interface {
	List(ctx context.Context, cursor string, pageSize int32, status store.ListingStatus) (store.Page, error)
}

type datedListing struct {
	id string
	at time.Time
}

func datedRepos(t *testing.T, rows []datedListing) map[string]listReader {
	t.Helper()
	pg, pool := newPGRepo(t.Context(), t)
	seed := make([]store.Listing, 0, len(rows))
	for _, r := range rows {
		seedPGListing(t.Context(), t, pg, r.id, 1)
		if _, err := pool.Exec(t.Context(), `UPDATE listings SET created_at = $2 WHERE id = $1`, r.id, r.at); err != nil {
			t.Fatalf("date %s: %v", r.id, err)
		}
		seed = append(seed, store.Listing{ID: r.id, Title: r.id, Currency: "VND", Status: "published", Stock: 1, CreatedAt: r.at})
	}
	return map[string]listReader{"postgres": pg, "memory": storetest.NewInMemoryListingRepository(seed...)}
}

func TestListReturnsNewestFirst(t *testing.T) {
	base := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	for name, r := range datedRepos(t, []datedListing{{"a", base}, {"z", base.Add(time.Second)}, {"m", base.Add(2 * time.Second)}}) {
		t.Run(name, func(t *testing.T) {
			page, err := r.List(t.Context(), "", 10, "published")
			if err != nil {
				t.Fatalf("List: %v", err)
			}
			if got, want := ids(page.Items), []string{"m", "z", "a"}; !equalStrings(got, want) || page.NextCursor != "" || page.Total != 3 {
				t.Fatalf("list = %v next %q total %d, want %v, no cursor, total 3", got, page.NextCursor, page.Total, want)
			}
		})
	}
}

func TestListPagesThroughEqualCreationTimes(t *testing.T) {
	base := time.Date(2026, 12, 1, 9, 0, 0, 123456000, time.UTC)
	rows := []datedListing{
		{"e1", base},
		{"e2", base},
		{"e3", base},
		{"older", base.Add(-time.Microsecond)},
		{"newer", base.Add(time.Microsecond)},
	}
	want := []string{"newer", "e3", "e2", "e1", "older"}
	for name, r := range datedRepos(t, rows) {
		t.Run(name, func(t *testing.T) {
			var got []string
			cursor := ""
			for range len(rows) + 1 {
				page, err := r.List(t.Context(), cursor, 2, "published")
				if err != nil {
					t.Fatalf("List(%q): %v", cursor, err)
				}
				got = append(got, ids(page.Items)...)
				if cursor = page.NextCursor; cursor == "" {
					break
				}
			}
			if !equalStrings(got, want) {
				t.Fatalf("pages = %v, want %v", got, want)
			}
		})
	}
}

func TestListRefusesMalformedCursor(t *testing.T) {
	at := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	for name, r := range datedRepos(t, []datedListing{{"a", at}}) {
		t.Run(name, func(t *testing.T) {
			for _, cursor := range []string{"a", "not-a-cursor", "yesterday|a", "2026-12-01T09:00:00Z", "2026-12-01T09:00:00Z|"} {
				if _, err := r.List(t.Context(), cursor, 10, "published"); !errors.Is(err, store.ErrInvalidCursor) {
					t.Errorf("cursor %q: err = %v, want ErrInvalidCursor", cursor, err)
				}
			}
		})
	}
}
