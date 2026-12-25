package store_test

import (
	"context"
	"errors"
	"maps"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/sharelink"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func share(t *testing.T, pool *pgxpool.Pool, creator, target string, utm map[string]string) string {
	t.Helper()
	link, err := sharelink.NewService(store.NewPostgresShareLinkRepo(pool)).CreateShareLink(context.Background(), creator, "listing", target, utm)
	if err != nil {
		t.Fatalf("CreateShareLink(%q, %s): %v", creator, target, err)
	}
	return link.ShortCode
}

func usedDaysAgo(t *testing.T, pool *pgxpool.Pool, code string, days int) {
	t.Helper()
	tag, err := pool.Exec(context.Background(), `UPDATE share_links SET last_used_at = $2 WHERE short_code = $1`, code, t0.Add(-time.Duration(days)*24*time.Hour))
	if err != nil || tag.RowsAffected() != 1 {
		t.Fatalf("set the last use of %s: %v", code, err)
	}
}

func purge(t *testing.T, pool *pgxpool.Pool, want int64) {
	t.Helper()
	n, err := store.NewPostgresShareLinkRepo(pool).PurgeUnused(context.Background(), t0.Add(-sharelink.UnusedRetention))
	if err != nil || n != want {
		t.Fatalf("PurgeUnused = %d, %v; want %d", n, err, want)
	}
}

func requireLinks(t *testing.T, pool *pgxpool.Pool, want ...string) {
	t.Helper()
	for _, code := range want {
		if _, err := store.NewPostgresShareLinkRepo(pool).Resolve(context.Background(), code); err != nil {
			t.Errorf("Resolve(%s) = %v, want the link", code, err)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM share_links`); n != len(want) {
		t.Errorf("share_links holds %d rows, want %d", n, len(want))
	}
}

func TestSharingTwiceGivesOneLink(t *testing.T) {
	pool := schemaPool(t)
	first := share(t, pool, "U", "l1", map[string]string{"utm_source": "zalo", "utm_medium": "chat"})
	if again := share(t, pool, "U", "l1", map[string]string{"utm_medium": "chat", "utm_source": "zalo"}); again != first {
		t.Errorf("the second share = %s, want %s", again, first)
	}
	var wg sync.WaitGroup
	var mu sync.Mutex
	codes := map[string]bool{}
	svc := sharelink.NewService(store.NewPostgresShareLinkRepo(pool))
	for range 20 {
		wg.Go(func() {
			link, err := svc.CreateShareLink(context.Background(), "", "listing", "l1", nil)
			if err != nil {
				t.Errorf("parallel share: %v", err)
				return
			}
			mu.Lock()
			defer mu.Unlock()
			codes[link.ShortCode] = true
		})
	}
	wg.Wait()
	if len(codes) != 1 {
		t.Fatalf("20 parallel shares of visitors gave %v, want one code", slices.Collect(maps.Keys(codes)))
	}
	visitor := slices.Collect(maps.Keys(codes))[0]
	other := share(t, pool, "", "l1", map[string]string{"utm_source": "zalo"})
	requireLinks(t, pool, first, visitor, other)
}

func TestACodeCollisionIsNotMistakenForTheSameLink(t *testing.T) {
	pool := schemaPool(t)
	r := store.NewPostgresShareLinkRepo(pool)
	if _, err := r.Create(t.Context(), &sharelink.ShareLink{ShortCode: "taken01", TargetType: "listing", TargetID: "l1", DedupeKey: "k1"}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.Create(t.Context(), &sharelink.ShareLink{ShortCode: "taken01", TargetType: "listing", TargetID: "l2", DedupeKey: "k2"}); !errors.Is(err, sharelink.ErrShortCodeExists) {
		t.Fatalf("a taken code = %v, want ErrShortCodeExists", err)
	}
	if got, err := r.Create(t.Context(), &sharelink.ShareLink{ShortCode: "fresh01", TargetType: "listing", TargetID: "l2", DedupeKey: "k2"}); err != nil || got.ShortCode != "fresh01" {
		t.Fatalf("the retry = %+v, %v; want the new code", got, err)
	}
	if got, err := r.Create(t.Context(), &sharelink.ShareLink{ShortCode: "taken01", TargetType: "listing", TargetID: "l2", DedupeKey: "k2"}); err != nil || got.ShortCode != "fresh01" {
		t.Fatalf("the same link with a taken code = %+v, %v; want the stored link", got, err)
	}
	if got, err := r.Resolve(t.Context(), "taken01"); err != nil || got.TargetID != "l1" {
		t.Errorf("the first link = %+v, %v; want it unchanged", got, err)
	}
}

func TestErasureRemovesTheKeyOfTheUser(t *testing.T) {
	pool := schemaPool(t)
	mine, visitor := share(t, pool, "U", "l1", nil), share(t, pool, "", "l1", nil)
	if err := store.NewPostgresReferralRepo(pool).EraseUser(t.Context(), "U"); err != nil {
		t.Fatalf("EraseUser: %v", err)
	}
	got := snapshot(t, pool, `SELECT short_code || ':' || created_by || ':' || (dedupe_key IS NULL) FROM share_links`)
	want := slices.Sorted(slices.Values([]string{mine + "::true", visitor + "::false"}))
	if got != want[0]+"|"+want[1] {
		t.Errorf("links after the erasure = %s, want %v", got, want)
	}
	if again := share(t, pool, "", "l1", nil); again != visitor {
		t.Errorf("a visitor shares again = %s, want %s", again, visitor)
	}
	requireLinks(t, pool, mine, visitor)
}

func TestOnlyUnusedLinksWithoutAnOwnerAreDeleted(t *testing.T) {
	pool := schemaPool(t)
	gone, kept := share(t, pool, "", "old", nil), share(t, pool, "", "recent", nil)
	owned, erased := share(t, pool, "W", "old", nil), share(t, pool, "U", "old", nil)
	if err := store.NewPostgresReferralRepo(pool).EraseUser(t.Context(), "U"); err != nil {
		t.Fatal(err)
	}
	execAll(t, pool, `INSERT INTO share_links (short_code, target_type, target_id, created_at, last_used_at) VALUES ('invite1', 'referral', 'REFA', '2020-01-01', '2020-01-01')`)
	for code, days := range map[string]int{gone: 181, erased: 181, owned: 181, kept: 179} {
		usedDaysAgo(t, pool, code, days)
	}
	purge(t, pool, 2)
	requireLinks(t, pool, kept, owned, "invite1")
	purge(t, pool, 0)
}

func TestAUseKeepsTheLink(t *testing.T) {
	pool := schemaPool(t)
	resolved, shared := share(t, pool, "", "l1", nil), share(t, pool, "", "l2", nil)
	usedDaysAgo(t, pool, resolved, 181)
	usedDaysAgo(t, pool, shared, 181)
	if _, err := store.NewPostgresShareLinkRepo(pool).Resolve(t.Context(), resolved); err != nil {
		t.Fatal(err)
	}
	if again := share(t, pool, "", "l2", nil); again != shared {
		t.Fatalf("shared again = %s, want %s", again, shared)
	}
	purge(t, pool, 0)
	requireLinks(t, pool, resolved, shared)
}

func TestTheLifecycleMigrationFillsTheLastUse(t *testing.T) {
	pool := openPool(t, testkit.MigratedDB(t).Owner)
	execAll(t, pool, `INSERT INTO share_links (short_code, target_type, target_id, created_at) VALUES ('old0001', 'listing', 'l1', '2026-01-02T03:04:05Z')`)
	down, up := readMigration(t, "0006_share_link_lifecycle.down.sql"), readMigration(t, "0006_share_link_lifecycle.up.sql")
	execAll(t, pool, down, up)
	if n := count(t, pool, `SELECT count(*) FROM share_links WHERE last_used_at = created_at AND dedupe_key IS NULL AND created_at = '2026-01-02T03:04:05Z'`); n != 1 {
		t.Error("an older link does not start with its creation as the last use")
	}
}
