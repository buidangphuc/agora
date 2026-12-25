package listing_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
)

func stockFixture(status string) (*listing.ListingService, *storetest.InMemoryListingRepository, *storetest.InMemoryTxWriter) {
	repo := storetest.NewInMemoryListingRepository(store.Listing{
		ID: "L-1", Title: "orig", Currency: "VND", Price: 100, Status: status, SellerID: "seller-a", Stock: 7,
		Variants: []store.Variant{
			{ID: "V1", ListingID: "L-1", Name: "one", Options: named("one"), Price: 10, Stock: 3},
			{ID: "V2", ListingID: "L-1", Name: "two", Options: named("two"), Price: 20, Stock: 4},
		},
	})
	txw := storetest.NewInMemoryTxWriter(repo)
	return listing.NewListingServiceWithOutbox(repo, txw), repo, txw
}

func stockEdit() store.Listing {
	return store.Listing{
		ID: "L-1", Title: "orig", Currency: "VND", Price: 100, Stock: 7,
		Variants: []store.Variant{
			{ID: "V1", Name: "one", Options: named("one"), Price: 10, Stock: 3},
			{ID: "V2", Name: "two", Options: named("two"), Price: 20, Stock: 4},
		},
	}
}

// Scenario: A restock adds to the current stock
func TestUpdateWithEventAppliesStockDelta(t *testing.T) {
	svc, repo, txw := stockFixture("published")
	edit := stockEdit()
	edit.StockDelta = 5
	var seen store.Listing
	out, err := svc.UpdateWithEvent(context.Background(), edit, "seller-a", false, func(l store.Listing) (store.OutboxRow, error) {
		seen = l
		return noEvent(l)
	})
	if err != nil {
		t.Fatalf("UpdateWithEvent: %v", err)
	}
	got, _ := repo.Get(context.Background(), "L-1")
	if out.Stock != 12 || got.Stock != 12 || seen.Stock != 12 {
		t.Fatalf("returned %d stored %d event %d, want 12 everywhere", out.Stock, got.Stock, seen.Stock)
	}
	if len(txw.Rows()) != 1 {
		t.Fatalf("outbox rows = %d, want 1", len(txw.Rows()))
	}
}

// Scenario: A variant restock is a delta
func TestUpdateWithEventAppliesVariantStockDelta(t *testing.T) {
	svc, repo, _ := stockFixture("published")
	edit := stockEdit()
	edit.VariantStockDeltas = []store.VariantStockDelta{{VariantID: "V1", Delta: 4}}
	if _, err := svc.UpdateWithEvent(context.Background(), edit, "seller-a", false, noEvent); err != nil {
		t.Fatalf("UpdateWithEvent: %v", err)
	}
	got, _ := repo.Get(context.Background(), "L-1")
	if got.Variants[0].Stock != 7 || got.Variants[1].Stock != 4 || got.Stock != 7 {
		t.Fatalf("V1 %d V2 %d base %d, want 7, 4, 7", got.Variants[0].Stock, got.Variants[1].Stock, got.Stock)
	}
}

// Scenario: A foreign or duplicated variant id is invalid
func TestUpdateWithEventRejectsUnknownOrDuplicateVariantIds(t *testing.T) {
	cases := map[string]func(l *store.Listing){
		"foreign id in listing.variants": func(l *store.Listing) {
			l.Variants = append(l.Variants, store.Variant{ID: "OTHER-LISTING-V", Name: "x", Options: named("x")})
		},
		"unknown id in deltas": func(l *store.Listing) {
			l.VariantStockDeltas = []store.VariantStockDelta{{VariantID: "nope", Delta: 1}}
		},
		"duplicate id in deltas": func(l *store.Listing) {
			l.VariantStockDeltas = []store.VariantStockDelta{{VariantID: "V1", Delta: 1}, {VariantID: "V1", Delta: 1}}
		},
	}
	for name, mutate := range cases {
		t.Run(name, func(t *testing.T) {
			svc, repo, txw := stockFixture("published")
			edit := stockEdit()
			edit.Title = "changed"
			mutate(&edit)
			_, err := svc.UpdateWithEvent(context.Background(), edit, "seller-a", false, noEvent)
			if !errors.Is(err, store.ErrVariantInvalid) {
				t.Fatalf("err = %v, want ErrVariantInvalid", err)
			}
			got, _ := repo.Get(context.Background(), "L-1")
			if got.Title != "orig" || got.Variants[0].Stock != 3 || len(txw.Rows()) != 0 {
				t.Fatalf("listing changed on a refused update: %+v rows=%d", got, len(txw.Rows()))
			}
		})
	}
}

// Scenario: A held or banned listing refuses a stock delta
func TestUpdateWithEventHeldRefusesStockDelta(t *testing.T) {
	for _, st := range []string{"held", "banned"} {
		for _, admin := range []bool{false, true} {
			svc, repo, _ := stockFixture(st)
			edit := stockEdit()
			edit.StockDelta = 5
			caller := "seller-a"
			if admin {
				caller = "admin-1"
			}
			_, err := svc.UpdateWithEvent(context.Background(), edit, caller, admin, noEvent)
			if !errors.Is(err, listing.ErrStatusLocked) {
				t.Fatalf("%s admin=%v: err = %v, want ErrStatusLocked", st, admin, err)
			}
			if got, _ := repo.Get(context.Background(), "L-1"); got.Stock != 7 {
				t.Fatalf("%s admin=%v: stock = %d, want 7", st, admin, got.Stock)
			}
		}
	}
}

// Scenario: A client-chosen id is ignored
func TestCreateWithEventIgnoresClientId(t *testing.T) {
	repo := storetest.NewInMemoryListingRepository()
	svc := listing.NewListingServiceWithOutbox(repo, storetest.NewInMemoryTxWriter(repo))
	ids := map[string]bool{}
	for _, title := range []string{"first", "second"} {
		l := newListing(title, "draft")
		l.ID = "mine"
		out, err := svc.CreateWithEvent(context.Background(), l, "seller-a", noEvent)
		if err != nil {
			t.Fatalf("CreateWithEvent: %v", err)
		}
		if out.ID == "mine" || out.ID == "" || ids[out.ID] {
			t.Fatalf("id = %q, want a fresh server-generated id", out.ID)
		}
		ids[out.ID] = true
	}
	if _, err := repo.Get(context.Background(), "mine"); !errors.Is(err, store.ErrNotFound) {
		t.Fatalf("listing with the client id exists: %v", err)
	}
}

func named(name string) []store.VariantOption {
	return []store.VariantOption{{Group: "size", CustomText: name}}
}
