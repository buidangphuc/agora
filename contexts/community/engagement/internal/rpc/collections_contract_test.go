package rpc_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
)

func TestCollectionRPCsAnswerTheContractFields(t *testing.T) {
	h := newHandler(t, deps{})
	buyer := userCtx("buyer-1")
	created, err := h.CreateCollection(buyer, &engagementv1.CreateCollectionRequest{Name: "Quà Tết"})
	if err != nil {
		t.Fatalf("CreateCollection: %v", err)
	}
	col := created.GetCollection()
	if col.GetId() == "" || col.GetUserId() != "buyer-1" || col.GetName() != "Quà Tết" || col.GetItemCount() != 0 ||
		time.Since(col.GetCreatedAt().AsTime()) > time.Minute {
		t.Fatalf("created collection = %v", col)
	}
	listed := func(wantItems int64) {
		t.Helper()
		res, err := h.ListCollections(buyer, &engagementv1.ListCollectionsRequest{})
		if err != nil || len(res.GetCollections()) != 1 {
			t.Fatalf("ListCollections = %v, %v, want one", res, err)
		}
		if c := res.GetCollections()[0]; c.GetId() != col.GetId() || c.GetName() != "Quà Tết" || c.GetItemCount() != wantItems {
			t.Errorf("listed collection = %v, want %d items", c, wantItems)
		}
	}
	items := func(page *commonv1.PageRequest, wantNext string, wantTotal int64, want ...string) {
		t.Helper()
		res, err := h.ListCollectionItems(buyer, &engagementv1.ListCollectionItemsRequest{CollectionId: col.GetId(), Page: page})
		if err != nil {
			t.Fatalf("ListCollectionItems: %v", err)
		}
		if !slices.Equal(res.GetListingIds(), want) || res.GetPage().GetNextCursor() != wantNext || res.GetPage().GetTotal() != wantTotal {
			t.Errorf("items = %v, want %v, next %q, total %d", res, want, wantNext, wantTotal)
		}
	}
	add := func(ctx context.Context, listing string) error {
		_, err := h.AddToCollection(ctx, &engagementv1.AddToCollectionRequest{CollectionId: col.GetId(), ListingId: listing})
		return err
	}
	remove := func(ctx context.Context, listing string) error {
		_, err := h.RemoveFromCollection(ctx, &engagementv1.RemoveFromCollectionRequest{CollectionId: col.GetId(), ListingId: listing})
		return err
	}

	listed(0)
	for _, listing := range []string{"l-1", "l-2"} {
		if err := add(buyer, listing); err != nil {
			t.Fatalf("AddToCollection: %v", err)
		}
	}
	listed(2)
	items(nil, "", 2, "l-1", "l-2")
	items(&commonv1.PageRequest{PageSize: 1}, "l-1", 2, "l-1")
	items(&commonv1.PageRequest{PageSize: 1, Cursor: "l-1"}, "", 2, "l-2")

	stranger := userCtx("buyer-2")
	_, listErr := h.ListCollectionItems(stranger, &engagementv1.ListCollectionItemsRequest{CollectionId: col.GetId()})
	for name, err := range map[string]error{"add": add(stranger, "l-3"), "remove": remove(stranger, "l-1"), "list items": listErr} {
		if status.Code(err) != codes.NotFound {
			t.Errorf("%s on the collection of another user = %v, want NotFound", name, err)
		}
	}
	if res, err := h.ListCollections(stranger, &engagementv1.ListCollectionsRequest{}); err != nil || len(res.GetCollections()) != 0 {
		t.Errorf("collections of another user = %v, %v, want none", res, err)
	}

	for _, listing := range []string{"l-1", "l-2"} {
		if err := remove(buyer, listing); err != nil {
			t.Fatalf("RemoveFromCollection: %v", err)
		}
	}
	items(nil, "", 0)
	listed(0)
}

func TestCollectionRPCsRefuseAnonymous(t *testing.T) {
	h := newHandler(t, deps{})
	_, createErr := h.CreateCollection(anonCtx(), &engagementv1.CreateCollectionRequest{Name: "x"})
	_, listErr := h.ListCollections(anonCtx(), &engagementv1.ListCollectionsRequest{})
	for name, err := range map[string]error{"CreateCollection": createErr, "ListCollections": listErr} {
		if status.Code(err) != codes.Unauthenticated {
			t.Errorf("anonymous %s = %v, want Unauthenticated", name, err)
		}
	}
}
