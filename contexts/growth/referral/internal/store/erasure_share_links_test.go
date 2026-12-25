package store_test

import (
	"context"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
)

const shareLinkRows = `SELECT row_to_json(l)::text FROM share_links l`

func shareCreators(t *testing.T, pool *pgxpool.Pool) string {
	t.Helper()
	return snapshot(t, pool, `SELECT short_code || ':' || created_by || ':' || target_id || ':' || click_count FROM share_links`)
}

func seedShareLinks(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	execAll(t, pool, `INSERT INTO share_links (short_code, target_type, target_id, click_count, created_by) VALUES
		('u1','listing','l1',4,'U'), ('u2','shop','s1',0,'U'), ('u3','referral','r1',1,'U'), ('w1','listing','l2',2,'W'), ('a1','listing','l3',5,'')`)
}

func TestEraseUserBlanksTheCreatorAndKeepsTheLinks(t *testing.T) {
	pool := seedErasureWorld(t)
	seedShareLinks(t, pool)
	r := store.NewPostgresReferralRepo(pool)
	if err := r.EraseUser(context.Background(), "U"); err != nil {
		t.Fatalf("EraseUser: %v", err)
	}
	want := "a1::l3:5|u1::l1:4|u2::s1:0|u3::r1:1|w1:W:l2:2"
	if got := shareCreators(t, pool); got != want {
		t.Errorf("share links after the erasure = %s, want %s", got, want)
	}
	if got := rowsOf(t, pool, "U"); got != "" {
		t.Errorf("referral rows of U remain: %s", got)
	}

	link, err := store.NewPostgresShareLinkRepo(pool).Resolve(context.Background(), "u1")
	if err != nil || link.TargetID != "l1" || link.ClickCount != 5 || link.CreatedBy != "" {
		t.Errorf("Resolve after the erasure = %+v, %v", link, err)
	}

	after := snapshot(t, pool, shareLinkRows)
	for _, id := range []string{"U", "nobody", "anonymous", ""} {
		if err := r.EraseUser(context.Background(), id); err != nil {
			t.Fatalf("EraseUser(%q): %v", id, err)
		}
	}
	if got := snapshot(t, pool, shareLinkRows); got != after {
		t.Errorf("a replay, an unknown or an anonymous id changed links:\nbefore %s\nafter  %s", after, got)
	}
}

func TestEraseUserRollsBackBothWhenTheShareLinksFail(t *testing.T) {
	db := testkit.MigratedDB(t)
	pool, owner := openPool(t, db.App), openPool(t, db.Owner)
	fillErasureWorld(t, pool)
	seedShareLinks(t, pool)
	r := store.NewPostgresReferralRepo(pool)
	execAll(t, owner, `CREATE FUNCTION share_fail() RETURNS trigger AS $$
BEGIN RAISE EXCEPTION 'injected failure'; END $$ LANGUAGE plpgsql`,
		`CREATE TRIGGER share_fail BEFORE UPDATE ON share_links FOR EACH ROW EXECUTE FUNCTION share_fail()`)
	everything := allRows + ` UNION ALL ` + shareLinkRows
	before := snapshot(t, pool, everything)

	err := r.EraseUser(context.Background(), "U")
	if err == nil || !strings.Contains(err.Error(), "injected failure") {
		t.Fatalf("EraseUser = %v, want the store error returned for retry", err)
	}
	if got := snapshot(t, pool, everything); got != before {
		t.Fatalf("partial erasure after failure:\nbefore %s\nafter  %s", before, got)
	}

	execAll(t, owner, `DROP TRIGGER share_fail ON share_links`)
	if err := r.EraseUser(context.Background(), "U"); err != nil {
		t.Fatalf("retry after recovery: %v", err)
	}
	if got := shareCreators(t, pool); strings.Contains(got, ":U:") || rowsOf(t, pool, "U") != "" {
		t.Errorf("rows remain after recovery: %s", got)
	}
}
