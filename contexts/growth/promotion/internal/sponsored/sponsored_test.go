package sponsored

import (
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/listing"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store/storefake"
)

func newSponsoredSvc() (*Service, *storefake.InMemoryAdCampaignRepository) {
	repo := storefake.NewInMemoryAdCampaignRepository()
	return New(repo, &fakeListings{owners: map[string]string{
		"listing-1": "seller-1", "listing-low": "seller-1", "listing-high": "seller-2", "listing-mid": "seller-3",
		"l1": "s1", "l2": "s1", "l3": "s1", "l4": "s1", "l5": "s1",
	}}, nil), repo
}

func TestCreateAdCampaignHappyPath(t *testing.T) {
	svc, _ := newSponsoredSvc()
	ctx := t.Context()

	c, err := svc.CreateAdCampaign(ctx, CreateAdCampaignParams{
		SellerID:  "seller-1",
		ListingID: "listing-1",
		Budget:    1000000,
		Bid:       5000,
	})
	if err != nil {
		t.Fatalf("CreateAdCampaign: %v", err)
	}
	if c.ID == "" {
		t.Fatal("expected generated id")
	}
	if c.SellerID != "seller-1" || c.ListingID != "listing-1" {
		t.Fatalf("unexpected campaign: %+v", c)
	}
	if c.Budget != 1000000 || c.Bid != 5000 {
		t.Fatalf("budget/bid not preserved: %+v", c)
	}
	if c.Status != store.AdCampaignStatusActive {
		t.Fatalf("status = %d, want active(%d)", c.Status, store.AdCampaignStatusActive)
	}
}

func TestListSponsoredSlotsBidOrdered(t *testing.T) {
	svc, _ := newSponsoredSvc()
	ctx := t.Context()

	mk := func(seller, listing string, bid int64) {
		if _, err := svc.CreateAdCampaign(ctx, CreateAdCampaignParams{
			SellerID: seller, ListingID: listing, Budget: 10 * bid, Bid: bid,
		}); err != nil {
			t.Fatalf("CreateAdCampaign(%s): %v", listing, err)
		}
	}
	mk("seller-1", "listing-low", 600)
	mk("seller-2", "listing-high", 900)
	mk("seller-3", "listing-mid", 700)

	slots, err := svc.ListSponsoredSlots(ctx, SlotsParams{ContextStr: "homepage"})
	if err != nil {
		t.Fatalf("ListSponsoredSlots: %v", err)
	}
	want := []string{"listing-high", "listing-mid", "listing-low"}
	if len(slots.ListingIDs) != len(want) {
		t.Fatalf("got %d listing ids, want %d: %v", len(slots.ListingIDs), len(want), slots.ListingIDs)
	}
	for i, w := range want {
		if slots.ListingIDs[i] != w {
			t.Fatalf("listing id[%d] = %q, want %q (full: %v)", i, slots.ListingIDs[i], w, slots.ListingIDs)
		}
	}
}

func TestListSponsoredSlotsEmpty(t *testing.T) {
	svc, _ := newSponsoredSvc()
	ctx := t.Context()

	slots, err := svc.ListSponsoredSlots(ctx, SlotsParams{})
	if err != nil {
		t.Fatalf("ListSponsoredSlots(empty): %v", err)
	}
	if len(slots.ListingIDs) != 0 || len(slots.Slots) != 0 {
		t.Fatalf("want no slots, got %v", slots)
	}
}

func TestCreateAdCampaignValidation(t *testing.T) {
	svc, repo := newSponsoredSvc()
	ctx := t.Context()

	cases := []struct {
		name string
		p    CreateAdCampaignParams
	}{
		{"missing seller", CreateAdCampaignParams{SellerID: "", ListingID: "l1", Bid: 1}},
		{"missing listing", CreateAdCampaignParams{SellerID: "s1", ListingID: "", Bid: 1}},
		{"negative budget", CreateAdCampaignParams{SellerID: "s1", ListingID: "l1", Budget: -1}},
		{"negative bid", CreateAdCampaignParams{SellerID: "s1", ListingID: "l1", Bid: -1}},
	}
	for _, tc := range cases {
		if _, err := svc.CreateAdCampaign(ctx, tc.p); !errors.Is(err, ErrInvalidAdCampaign) {
			t.Fatalf("%s: err = %v, want ErrInvalidAdCampaign", tc.name, err)
		}
	}

	slots, err := svc.ListSponsoredSlots(ctx, SlotsParams{})
	if err != nil {
		t.Fatalf("ListSponsoredSlots: %v", err)
	}
	if len(slots.ListingIDs) != 0 {
		t.Fatalf("rejected creates leaked campaigns: %v", slots)
	}
	if active, _ := repo.ListActive(ctx, time.Now(), 10); len(active) != 0 {
		t.Fatalf("repo has %d active campaigns after rejects, want 0", len(active))
	}
}

func TestCreateAdCampaignCaps(t *testing.T) {
	ctx := t.Context()
	svc, repo := newSponsoredSvc()

	if _, err := svc.CreateAdCampaign(ctx, CreateAdCampaignParams{
		SellerID: "s1", ListingID: "l1", Bid: DefaultMaxAdBid, Budget: DefaultMaxAdBudget,
	}); err != nil {
		t.Fatalf("at-limit: %v", err)
	}
	for name, p := range map[string]CreateAdCampaignParams{
		"bid above cap":    {SellerID: "s1", ListingID: "l2", Bid: DefaultMaxAdBid + 1},
		"budget above cap": {SellerID: "s1", ListingID: "l3", Budget: DefaultMaxAdBudget + 1},
		"huge bid":         {SellerID: "s1", ListingID: "l4", Bid: 1 << 62},
	} {
		if _, err := svc.CreateAdCampaign(ctx, p); !errors.Is(err, ErrInvalidAdCampaign) {
			t.Fatalf("%s: err = %v, want ErrInvalidAdCampaign", name, err)
		}
	}
	if active, _ := repo.ListActive(ctx, time.Now(), 10); len(active) != 1 {
		t.Fatalf("repo has %d campaigns, want 1", len(active))
	}

	svc.WithLimits(10, 20)
	if _, err := svc.CreateAdCampaign(ctx, CreateAdCampaignParams{SellerID: "s1", ListingID: "l5", Bid: 11}); !errors.Is(err, ErrInvalidAdCampaign) {
		t.Fatalf("custom bid cap: %v", err)
	}
	svc.WithLimits(0, 0) // non-positive keeps the configured value, never unbounded
	if _, err := svc.CreateAdCampaign(ctx, CreateAdCampaignParams{SellerID: "s1", ListingID: "l5", Bid: 11}); !errors.Is(err, ErrInvalidAdCampaign) {
		t.Fatalf("zero limits must not unbound: %v", err)
	}
}

func TestCreateAdCampaignRequiresOwnership(t *testing.T) {
	owners := map[string]string{"mine": "s1", "theirs": "s2"}
	cases := []struct {
		name     string
		listings *fakeListings
		listing  string
		want     error
	}{
		{"own listing ok", &fakeListings{owners: owners}, "mine", nil},
		{"foreign listing denied", &fakeListings{owners: owners}, "theirs", listing.ErrNotOwner},
		{"listing not found", &fakeListings{owners: owners}, "ghost", listing.ErrNotFound},
		{"lookup failed", &fakeListings{err: errors.New("dial tcp: refused")}, "mine", listing.ErrLookupFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			repo := storefake.NewInMemoryAdCampaignRepository()
			svc := New(repo, tc.listings, nil)
			_, err := svc.CreateAdCampaign(t.Context(), CreateAdCampaignParams{SellerID: "s1", ListingID: tc.listing, Bid: 500, Budget: 5000})
			stored, _ := repo.ListActive(t.Context(), time.Now(), 10)
			if tc.want == nil {
				if err != nil || len(stored) != 1 {
					t.Fatalf("err = %v, stored = %d, want nil and 1", err, len(stored))
				}
				return
			}
			if !errors.Is(err, tc.want) {
				t.Fatalf("err = %v, want %v", err, tc.want)
			}
			if len(stored) != 0 {
				t.Fatalf("stored %d campaigns despite failed ownership check", len(stored))
			}
		})
	}
}
