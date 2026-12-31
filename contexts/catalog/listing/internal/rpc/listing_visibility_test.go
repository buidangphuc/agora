package rpc_test

import (
	"context"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/rpc"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

func typedCtx(id, typ string, scopes ...string) context.Context {
	return auth.WithPrincipal(context.Background(), auth.Principal{ID: id, Type: auth.PrincipalType(typ), Scopes: scopes})
}

func visFixture(t *testing.T) (h *rpc.ListingHandler, draftID, rejectedID, pubID string) {
	t.Helper()
	// Seeded directly: seller-supplied REJECTED is ignored on create (status ownership),
	// so a rejected row can only come from the server side.
	mk := func(id, st string) store.Listing {
		return store.Listing{ID: id, Title: "t", Price: 1, Currency: "VND", Status: store.ListingStatus(st), Stock: 1, SellerID: "seller-a"}
	}
	repo := storetest.NewInMemoryListingRepository(
		mk("vis-draft", "draft"), mk("vis-rejected", "rejected"), mk("vis-pub", "published"))
	h = rpc.NewListingHandler(listing.NewListingService(repo), nil, nil)
	draftID, rejectedID, pubID = "vis-draft", "vis-rejected", "vis-pub"
	return
}

func code(err error) codes.Code { return status.Code(err) }

func TestGetListingVisibility(t *testing.T) {
	h, draft, rejected, pub := visFixture(t)
	anon := typedCtx("anonymous", "anonymous", "listing.read")
	otherSeller := typedCtx("seller-b", "user", "listing.read", "listing.write")
	owner := typedCtx("seller-a", "user", "listing.read", "listing.write")
	admin := typedCtx("admin-1", "user", "listing.read", "admin", "moderation.view")
	svc := typedCtx("service-promotion", "service", "listing.read")

	get := func(ctx context.Context, id string) error {
		_, err := h.GetListing(ctx, &listingv1.GetListingRequest{Id: id})
		return err
	}
	for _, id := range []string{draft, rejected} {
		if c := code(get(anon, id)); c != codes.NotFound {
			t.Errorf("anonymous %s: want NotFound got %v", id, c)
		}
		if c := code(get(otherSeller, id)); c != codes.NotFound {
			t.Errorf("stranger seller %s: want NotFound got %v", id, c)
		}
		for name, ctx := range map[string]context.Context{"owner": owner, "admin": admin, "service": svc} {
			if err := get(ctx, id); err != nil {
				t.Errorf("%s %s: want ok got %v", name, id, err)
			}
		}
	}
	// Same body as an unknown id (no existence oracle).
	e1, e2 := get(anon, draft), get(anon, "does-not-exist")
	if status.Convert(e1).Message() != status.Convert(e2).Message() || code(e2) != codes.NotFound {
		t.Errorf("draft vs unknown differ: %v / %v", e1, e2)
	}
	// A user principal with service-looking scopes is not a service.
	if c := code(get(typedCtx("seller-b", "user", "listing.read", "listing.write", "inventory.write"), draft)); c != codes.NotFound {
		t.Errorf("user with service-like scopes: want NotFound got %v", c)
	}
	if err := get(anon, pub); err != nil {
		t.Errorf("anonymous published: %v", err)
	}
}

func TestListListingsVisibility(t *testing.T) {
	h, _, _, _ := visFixture(t)
	anon := typedCtx("anonymous", "anonymous", "listing.read")
	buyer := typedCtx("buyer-1", "user", "listing.read")
	admin := typedCtx("admin-1", "user", "listing.read", "admin", "moderation.view")
	svc := typedCtx("service-promotion", "service", "listing.read")

	list := func(ctx context.Context, st listingv1.ListingStatus) (*listingv1.ListListingsResponse, error) {
		return h.ListListings(ctx, &listingv1.ListListingsRequest{StatusFilter: st})
	}
	for _, st := range []listingv1.ListingStatus{listingv1.ListingStatus_LISTING_STATUS_UNSPECIFIED, listingv1.ListingStatus_LISTING_STATUS_PUBLISHED} {
		res, err := list(anon, st)
		if err != nil {
			t.Fatalf("anon status=%q: %v", st, err)
		}
		for _, l := range res.Listings {
			if l.Status != listingv1.ListingStatus_LISTING_STATUS_PUBLISHED {
				t.Errorf("status=%q leaked %v", st, l.Status)
			}
		}
		if res.Page.Total != int64(len(res.Listings)) || len(res.Listings) == 0 {
			t.Errorf("status=%q total=%d len=%d", st, res.Page.Total, len(res.Listings))
		}
	}
	for _, st := range []listingv1.ListingStatus{listingv1.ListingStatus_LISTING_STATUS_DRAFT, listingv1.ListingStatus_LISTING_STATUS_REJECTED} {
		for name, ctx := range map[string]context.Context{"anonymous": anon, "buyer": buyer} {
			if _, err := list(ctx, st); code(err) != codes.PermissionDenied {
				t.Errorf("%s status=%s: want PermissionDenied got %v", name, st, err)
			}
		}
	}
	for name, ctx := range map[string]context.Context{"admin": admin, "service": svc} {
		res, err := list(ctx, listingv1.ListingStatus_LISTING_STATUS_DRAFT)
		if err != nil || len(res.Listings) != 1 {
			t.Errorf("%s draft: err=%v n=%v", name, err, res)
		}
		if _, err := list(ctx, listingv1.ListingStatus(99)); code(err) != codes.InvalidArgument {
			t.Errorf("%s status 99: want InvalidArgument got %v", name, err)
		}
	}
}

func TestListMyListingsKeepsOwnerDrafts(t *testing.T) {
	h, _, _, _ := visFixture(t)
	res, err := h.ListMyListings(typedCtx("seller-a", "user", "listing.write"), &listingv1.ListMyListingsRequest{})
	if err != nil || len(res.Listings) != 3 {
		t.Fatalf("ListMyListings: err=%v n=%d", err, len(res.GetListings()))
	}
}
