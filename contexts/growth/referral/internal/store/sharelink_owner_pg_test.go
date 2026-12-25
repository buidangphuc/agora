package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/sharelink"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
)

func TestTheStoreListsAndDeletesOnlyTheLinksOfTheOwner(t *testing.T) {
	pool := schemaPool(t)
	r := store.NewPostgresShareLinkRepo(pool)
	execAll(t, pool, `INSERT INTO share_links (short_code, target_type, target_id, click_count, created_by, created_at) VALUES
		('u1','listing','l1',4,'U','2026-01-01'), ('u2','referral','REFU',0,'U','2026-01-02'), ('u3','shop','s1',0,'U','2026-01-03'),
		('w1','listing','l1',0,'W','2026-01-04'), ('a1','listing','l1',0,'','2026-01-05')`)
	links, err := r.ListByCreator(t.Context(), "U", 2, 1)
	if err != nil || len(links) != 2 || links[0].ShortCode != "u2" || links[1].ShortCode != "u1" || links[1].ClickCount != 4 {
		t.Fatalf("second page = %+v, %v; want u2 and u1", links, err)
	}
	for _, tc := range []struct {
		user, code string
		want       error
	}{
		{"W", "u1", sharelink.ErrShareLinkNotFound},
		{"W", "u2", sharelink.ErrShareLinkNotFound},
		{"U", "a1", sharelink.ErrShareLinkNotFound},
		{"U", "u2", sharelink.ErrInviteLink},
		{"U", "u1", nil},
		{"U", "u1", sharelink.ErrShareLinkNotFound},
	} {
		if err := r.Delete(context.Background(), tc.user, tc.code); !errors.Is(err, tc.want) {
			t.Errorf("%s deletes %s = %v, want %v", tc.user, tc.code, err, tc.want)
		}
	}
	if got := snapshot(t, pool, `SELECT short_code FROM share_links`); got != "a1|u2|u3|w1" {
		t.Errorf("links left = %s", got)
	}
}
