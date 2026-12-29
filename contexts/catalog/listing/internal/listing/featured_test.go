package listing_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
)

type sfEnt struct {
	ent     listing.Entitlements
	err     error
	calls   int
	sellers []string
}

func (f *sfEnt) Get(_ context.Context, sellerID string) (listing.Entitlements, error) {
	f.calls++
	f.sellers = append(f.sellers, sellerID)
	return f.ent, f.err
}

type spyListings struct {
	store.ListingRepository
	batchCalls int
	getCalls   int
	failWith   error
}

func (s *spyListings) GetByIDs(ctx context.Context, ids []string) (map[string]store.Listing, error) {
	s.batchCalls++
	if s.failWith != nil {
		return nil, s.failWith
	}
	return s.ListingRepository.GetByIDs(ctx, ids)
}

func (s *spyListings) Get(ctx context.Context, id string) (store.Listing, error) {
	s.getCalls++
	return s.ListingRepository.Get(ctx, id)
}

func ownedListings() []store.Listing {
	var ls []store.Listing
	for _, id := range []string{"A", "B", "C", "D", "E", "F", "G"} {
		ls = append(ls, store.Listing{ID: id, Title: id, SellerID: "seller-a", Status: "published"})
	}
	ls = append(ls, store.Listing{ID: "X", Title: "X", SellerID: "seller-b", Status: "published"})
	return ls
}

type memFeatured struct{ ids map[string][]string }

func (m *memFeatured) ShopOwner(_ context.Context, shopID string) (string, error) {
	return "seller-" + shopID, nil
}

func (m *memFeatured) SetFeatured(_ context.Context, shopID, _ string, ids []string) error {
	m.ids[shopID] = ids
	return nil
}

func (m *memFeatured) FeaturedIDs(_ context.Context, shopID string, _ bool) ([]string, error) {
	return m.ids[shopID], nil
}

func newFeatured() (*listing.FeaturedService, *memFeatured, *spyListings) {
	repo := &memFeatured{ids: map[string][]string{}}
	spy := &spyListings{ListingRepository: storetest.NewInMemoryListingRepository(ownedListings()...)}
	return listing.NewFeaturedService(repo, spy, nil), repo, spy
}

func setA(svc *listing.FeaturedService, ids ...string) error {
	_, err := svc.Set(context.Background(), "a", "seller-a", ids)
	return err
}

func assertNotStored(t *testing.T, repo *memFeatured) {
	t.Helper()
	if len(repo.ids) != 0 {
		t.Fatalf("expected nothing stored, have %v", repo.ids)
	}
}

func TestSetSixFeaturedSavedInOrder(t *testing.T) {
	svc, repo, _ := newFeatured()
	want := []string{"C", "A", "F", "B", "E", "D"}
	if err := setA(svc, want...); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if !slices.Equal(repo.ids["a"], want) {
		t.Fatalf("stored %v, want %v", repo.ids["a"], want)
	}
}

func TestSetSevenFeaturedRejected(t *testing.T) {
	svc, repo, _ := newFeatured()
	if err := setA(svc, "A", "B", "C", "D", "E", "F", "G"); !errors.Is(err, listing.ErrTooManyFeatured) {
		t.Fatalf("err = %v, want ErrTooManyFeatured", err)
	}
	assertNotStored(t, repo)
}

func TestSetFeaturedForeignAndUnknownSameError(t *testing.T) {
	svc, repo, _ := newFeatured()
	errUnknown := setA(svc, "nope")
	errForeign := setA(svc, "A", "X")
	if !errors.Is(errUnknown, listing.ErrFeaturedInvalid) || !errors.Is(errForeign, listing.ErrFeaturedInvalid) {
		t.Fatalf("errs = %v / %v, want ErrFeaturedInvalid", errUnknown, errForeign)
	}
	if errUnknown.Error() != errForeign.Error() {
		t.Fatalf("messages differ: %q vs %q", errUnknown, errForeign)
	}
	assertNotStored(t, repo)
}

func TestSetFeaturedDuplicateOrEmptyRejected(t *testing.T) {
	for _, ids := range [][]string{{"A", "A"}, {"A", ""}} {
		svc, repo, _ := newFeatured()
		if err := setA(svc, ids...); !errors.Is(err, listing.ErrFeaturedInvalid) {
			t.Fatalf("ids %q: err = %v, want ErrFeaturedInvalid", ids, err)
		}
		assertNotStored(t, repo)
	}
}

func TestSetFeaturedSingleBatchedLookup(t *testing.T) {
	svc, _, spy := newFeatured()
	if err := setA(svc, "A", "B", "C", "D", "E", "F"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if spy.batchCalls != 1 || spy.getCalls != 0 {
		t.Fatalf("batch calls = %d, single Get calls = %d; want 1 and 0", spy.batchCalls, spy.getCalls)
	}
}

func TestSetFeaturedLookupErrorStoresNothing(t *testing.T) {
	svc, repo, spy := newFeatured()
	spy.failWith = errors.New("db down")
	err := setA(svc, "A")
	if err == nil {
		t.Fatal("expected an error")
	}
	if errors.Is(err, listing.ErrFeaturedInvalid) || errors.Is(err, listing.ErrTooManyFeatured) {
		t.Fatalf("lookup failure must not be an invalid-argument error, got %v", err)
	}
	assertNotStored(t, repo)
}

func sfIDs(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = fmt.Sprintf("l-%d", i)
	}
	return out
}

func planEnv(featured int64) (*listing.FeaturedService, *memFeatured, *sfEnt) {
	repo := &memFeatured{ids: map[string][]string{}}
	owned := make([]store.Listing, 0, 200)
	for _, id := range sfIDs(200) {
		owned = append(owned, store.Listing{ID: id, Title: id, SellerID: "seller-a", Status: "published"})
	}
	ent := &sfEnt{ent: listing.Entitlements{MaxListings: 10, FeaturedListings: featured}}
	svc := listing.NewFeaturedService(repo, storetest.NewInMemoryListingRepository(owned...), nil).WithEntitlements(ent)
	return svc, repo, ent
}

func TestFeaturedPlanCap(t *testing.T) {
	for name, c := range map[string]struct {
		plan int64
		n    int
		want error
	}{
		"above":                    {5, 6, listing.ErrFeaturedLimit},
		"at":                       {5, 5, nil},
		"plan overrides fixed max": {50, 9, nil},
		"free seller":              {0, 1, listing.ErrFeaturedLimit},
		"unlimited":                {-1, 200, nil},
	} {
		svc, repo, _ := planEnv(c.plan)
		if err := setA(svc, sfIDs(c.n)...); !errors.Is(err, c.want) {
			t.Errorf("%s: err = %v, want %v", name, err, c.want)
		}
		want := c.n
		if c.want != nil {
			want = 0
		}
		if got := len(repo.ids["a"]); got != want {
			t.Errorf("%s: stored %d ids, want %d", name, got, want)
		}
	}
}

func TestFeaturedPlanIsTheOwners(t *testing.T) {
	svc, repo, ent := planEnv(50)
	if _, err := svc.Set(context.Background(), "a", "seller-b", sfIDs(1)); !errors.Is(err, listing.ErrForbidden) {
		t.Fatalf("err = %v, want ErrForbidden", err)
	}
	if ent.calls != 0 {
		t.Errorf("entitlements called %d times for a stranger", ent.calls)
	}
	assertNotStored(t, repo)
	if err := setA(svc, sfIDs(3)...); err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(ent.sellers, []string{"seller-a"}) {
		t.Errorf("entitlement looked up for %v", ent.sellers)
	}
}

func TestFeaturedFailsClosed(t *testing.T) {
	svc, repo, ent := planEnv(5)
	ent.err = fmt.Errorf("%w: down", listing.ErrEntitlementsUnavailable)
	if err := setA(svc, sfIDs(1)...); !errors.Is(err, listing.ErrEntitlementsUnavailable) {
		t.Fatalf("err = %v, want ErrEntitlementsUnavailable", err)
	}
	assertNotStored(t, repo)
	calls := ent.calls
	if err := setA(svc); err != nil || ent.calls != calls {
		t.Errorf("clearing needed the plan: err=%v calls=%d", err, ent.calls-calls)
	}
}
