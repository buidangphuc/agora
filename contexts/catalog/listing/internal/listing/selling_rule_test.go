package listing_test

import (
	"context"
	"errors"
	"testing"

	"github.com/google/uuid"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

type sellingRig struct {
	shopRig
	ai *fakeAI
}

func newSellingRig(t *testing.T) sellingRig {
	t.Helper()
	r := sellingRig{shopRig: newShopRig(t, &fakeShopServer{silent: true}), ai: allowAI()}
	r.listings.WithScreener(termsFile(t), r.ai)
	r.shopStatus(t, "active", 1)
	return r
}

func (r sellingRig) shopStatus(t *testing.T, status string, version int64) {
	t.Helper()
	if err := r.copies.ApplyShop(t.Context(), store.Shop{ShopID: "shop-1", OwnerID: "owner-1", Status: status, Province: "ha_noi", Version: version}); err != nil {
		t.Fatal(err)
	}
}

func (r sellingRig) make(t *testing.T, status string) string {
	t.Helper()
	l, err := r.listings.CreateWithEvent(t.Context(), store.Listing{Title: "clean", Price: 1000, Currency: "VND", Stock: 5, Status: status}, "owner-1", anyEvent)
	if err != nil {
		t.Fatalf("create %s: %v", status, err)
	}
	return l.ID
}

func (r sellingRig) stored(t *testing.T, id string) store.Listing {
	t.Helper()
	l, err := r.repo.Get(t.Context(), id)
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func (r sellingRig) edit(t *testing.T, id string, change func(*store.Listing)) error {
	t.Helper()
	l := r.stored(t, id)
	change(&l)
	_, err := r.listings.UpdateWithEvent(t.Context(), l, "owner-1", false, anyEvent)
	return err
}

func (r sellingRig) offer(t *testing.T, id string, price int64) store.OfferStatus {
	t.Helper()
	current := r.stored(t, id)
	out, err := r.listings.UpdateOffers(t.Context(), "owner-1", uuid.NewString(), []listing.OfferUpdate{{
		ListingID: id, OfferItem: store.OfferItem{Price: &store.PriceChange{Price: price, Expected: current.Price}},
	}}, anyEvent)
	if err != nil {
		t.Fatal(err)
	}
	return out[0].Status
}

func TestAClosedShopPublishesNothing(t *testing.T) {
	r := newSellingRig(t)
	draft := r.make(t, "draft")
	r.shopStatus(t, "closed", 2)
	before := r.ai.calls

	err := r.edit(t, draft, func(l *store.Listing) { l.Status = "published" })
	if !errors.Is(err, store.ErrShopNotSelling) {
		t.Errorf("publish a draft = %v, want ErrShopNotSelling", err)
	}
	_, err = r.listings.CreateWithEvent(t.Context(), store.Listing{Title: "clean", Price: 1000, Currency: "VND", Status: "published"}, "owner-1", anyEvent)
	if !errors.Is(err, store.ErrShopNotSelling) {
		t.Errorf("create published = %v, want ErrShopNotSelling", err)
	}
	if r.ai.calls != before {
		t.Errorf("screen calls = %d, want none", r.ai.calls-before)
	}
	if got := r.stored(t, draft).Status; got != "draft" {
		t.Errorf("draft status = %q", got)
	}
	if got := r.stored(t, r.make(t, "draft")).Status; got != "draft" {
		t.Errorf("new draft status = %q", got)
	}
}

func TestAListingHeldByTheShopCanBeEdited(t *testing.T) {
	r := newSellingRig(t)
	id := r.make(t, "published")
	r.shopStatus(t, "closed", 2)
	held := func(step string) {
		t.Helper()
		if got := r.stored(t, id); got.Status != "held" || got.ModerationReasonCode != store.ReasonShopNotActive {
			t.Fatalf("%s: status %q reason %q, want held shop_not_active", step, got.Status, got.ModerationReasonCode)
		}
	}
	held("closed")

	if got := r.offer(t, id, 2000); got != store.OfferOK {
		t.Errorf("price change = %v, want OK", got)
	}
	if err := r.edit(t, id, func(l *store.Listing) { l.StockDelta = 3 }); err != nil {
		t.Errorf("stock change: %v", err)
	}
	held("stock")
	if err := r.edit(t, id, func(l *store.Listing) { l.Title = "clean again" }); err != nil {
		t.Errorf("clean title: %v", err)
	}
	held("clean title")
	if err := r.edit(t, id, func(l *store.Listing) { l.Title = "replica" }); err != nil {
		t.Errorf("forbidden title: %v", err)
	}
	if got := r.stored(t, id); got.Status != "pending_review" || got.ModerationReasonCode != "" {
		t.Fatalf("after a forbidden word: status %q reason %q, want pending_review", got.Status, got.ModerationReasonCode)
	}
	r.shopStatus(t, "active", 3)
	if got := r.stored(t, id).Status; got != "pending_review" {
		t.Errorf("after reopening = %q, want pending_review", got)
	}

	second := r.make(t, "published")
	r.shopStatus(t, "closed", 4)
	if err := r.edit(t, second, func(l *store.Listing) { l.Status = "draft" }); err != nil {
		t.Fatalf("back to draft: %v", err)
	}
	r.shopStatus(t, "active", 5)
	if got := r.stored(t, second).Status; got != "draft" {
		t.Errorf("after reopening = %q, want draft", got)
	}
}

func TestABanStillLocksAHeldListing(t *testing.T) {
	r := newSellingRig(t)
	id := r.make(t, "published")
	if _, err := r.writer.HoldSellerListings(t.Context(), "owner-1", uuid.NewString(), modT0, anyEvent); err != nil {
		t.Fatal(err)
	}
	r.shopStatus(t, "closed", 2)

	if err := r.edit(t, id, func(l *store.Listing) { l.Title = "clean again" }); !errors.Is(err, listing.ErrStatusLocked) {
		t.Errorf("edit = %v, want ErrStatusLocked", err)
	}
	if _, err := r.listings.DeleteWithEvent(t.Context(), id, "owner-1", false, anyEvent); !errors.Is(err, listing.ErrStatusLocked) {
		t.Errorf("delete = %v, want ErrStatusLocked", err)
	}
	if got := r.offer(t, id, 2000); got != store.OfferLocked {
		t.Errorf("offer = %v, want LOCKED", got)
	}
}

type staleRead struct {
	store.ListingRepository
	seen store.Listing
}

func (s staleRead) Get(context.Context, string) (store.Listing, error) { return s.seen, nil }

func TestADeleteThatRacesABanIsRefused(t *testing.T) {
	r := newSellingRig(t)
	id := r.make(t, "published")
	r.shopStatus(t, "closed", 2)
	seen := r.stored(t, id)
	if _, err := r.writer.HoldSellerListings(t.Context(), "owner-1", uuid.NewString(), modT0, anyEvent); err != nil {
		t.Fatal(err)
	}

	late := listing.NewListingServiceWithOutbox(staleRead{r.repo, seen}, r.writer)
	if _, err := late.DeleteWithEvent(t.Context(), id, "owner-1", false, anyEvent); !errors.Is(err, store.ErrStatusChanged) {
		t.Errorf("delete = %v, want ErrStatusChanged", err)
	}
	if got := r.stored(t, id).Status; got != "held" {
		t.Errorf("status = %q, want held", got)
	}
}
