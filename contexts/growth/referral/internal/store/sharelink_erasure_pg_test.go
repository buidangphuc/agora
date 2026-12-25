package store_test

import (
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/sharelink"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
)

func TestErasureDeletesTheLinksToTheShopOfTheUser(t *testing.T) {
	// REF-23
	const seller, otherSeller = "6f9619ff-8b86-4d01-b42d-00cf4fc964ff", "0b8f3c52-3d0e-4a53-9a43-3f2d6a1f7c10"
	pool := schemaPool(t)
	repo := store.NewPostgresShareLinkRepo(pool)
	svc := sharelink.NewService(repo)
	link := func(creator, kind, target string) string {
		t.Helper()
		l, err := svc.CreateShareLink(t.Context(), creator, kind, target, nil)
		if err != nil {
			t.Fatalf("CreateShareLink(%s, %s): %v", creator, kind, err)
		}
		return l.ShortCode
	}
	gone := []string{link("W", "seller", seller), link("W", "shop", seller), link("", "shop", seller)}
	otherShop, listing := link("W", "shop", otherSeller), link("W", "listing", "l1")

	if err := store.NewPostgresReferralRepo(pool).EraseUser(t.Context(), seller); err != nil {
		t.Fatalf("EraseUser: %v", err)
	}
	for _, code := range gone {
		if _, err := repo.Resolve(t.Context(), code); !errors.Is(err, sharelink.ErrShareLinkNotFound) {
			t.Errorf("a link to the shop of the erased seller = %v, want ErrShareLinkNotFound", err)
		}
	}
	if n := count(t, pool, `SELECT count(*) FROM share_links l WHERE position('`+seller+`' in l::text) > 0`); n != 0 {
		t.Errorf("%d share links still hold the id of the erased seller", n)
	}
	requireLinks(t, pool, otherShop, listing)
}
