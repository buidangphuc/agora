package rpc_test

import (
	"context"
	"fmt"
	"slices"
	"testing"
	"time"

	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/rpc"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

type batchCountingRepo struct {
	*storetest.InMemoryListingRepository
	batches int
}

func (r *batchCountingRepo) GetByIDs(ctx context.Context, ids []string) (map[string]store.Listing, error) {
	r.batches++
	return r.InMemoryListingRepository.GetByIDs(ctx, ids)
}

func batchFixture(t *testing.T) (*rpc.ListingHandler, *batchCountingRepo) {
	t.Helper()
	mk := func(id, seller, st string) store.Listing {
		return store.Listing{ID: id, Title: "Title " + id, Description: "long text", Price: 1, Currency: "VND", Status: store.ListingStatus(st), SellerID: seller, Stock: 1}
	}
	rejected := mk("rejected-a", "seller-a", "rejected")
	rejected.ModerationReasonCode = "misleading"
	rejected.ModerationNote = "fix the title"
	rejected.ScreenFlags = []store.ScreenFlag{{Keyword: "replica"}}
	rejected.ModerationDecidedAt = time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC)
	withVariant := mk("pub-1", "seller-a", "published")
	withVariant.Variants = []store.Variant{{ID: "v1", ListingID: "pub-1", Name: "Blue", Price: 2, Stock: 1}}
	repo := &batchCountingRepo{InMemoryListingRepository: storetest.NewInMemoryListingRepository(
		withVariant, mk("pub-2", "seller-b", "published"), mk("draft-b", "seller-b", "draft"), rejected)}
	return rpc.NewListingHandler(listing.NewListingService(repo), nil, nil), repo
}

func batchIDs(res *listingv1.BatchGetListingsResponse) []string {
	out := make([]string, 0, len(res.GetListings()))
	for _, l := range res.GetListings() {
		out = append(out, l.GetId())
	}
	return out
}

func TestBatchGetListingsKeepsOrderAndOmitsHidden(t *testing.T) {
	h, repo := batchFixture(t)
	anon := typedCtx("anonymous", "anonymous", "listing.read")
	res, err := h.BatchGetListings(anon, &listingv1.BatchGetListingsRequest{
		Ids: []string{"pub-2", "draft-b", "unknown", "rejected-a", "pub-1"},
	})
	if err != nil {
		t.Fatalf("BatchGetListings: %v", err)
	}
	if got, want := batchIDs(res), []string{"pub-2", "pub-1"}; !slices.Equal(got, want) {
		t.Fatalf("ids = %v, want %v", got, want)
	}
	if repo.batches != 1 {
		t.Errorf("store batches = %d, want 1", repo.batches)
	}
	if _, err := h.BatchGetListings(typedCtx("u", "user", "order.read"), &listingv1.BatchGetListingsRequest{Ids: []string{"pub-1"}}); code(err) != codes.PermissionDenied {
		t.Errorf("without listing.read: %v, want PermissionDenied", err)
	}
	if _, err := h.BatchGetListings(context.Background(), &listingv1.BatchGetListingsRequest{Ids: []string{"pub-1"}}); code(err) != codes.Unauthenticated {
		t.Errorf("without a principal: %v, want Unauthenticated", err)
	}
}

func TestBatchGetListingsOwnerAndStaff(t *testing.T) {
	h, _ := batchFixture(t)
	req := &listingv1.BatchGetListingsRequest{Ids: []string{"rejected-a", "draft-b"}}

	res, err := h.BatchGetListings(typedCtx("seller-a", "user", "listing.read", "listing.write"), req)
	if err != nil {
		t.Fatalf("owner: %v", err)
	}
	if got := batchIDs(res); !slices.Equal(got, []string{"rejected-a"}) {
		t.Fatalf("owner ids = %v, want only their own listing", got)
	}
	m := res.GetListings()[0].GetModeration()
	if m.GetReason() != listingv1.ModerationReason_MODERATION_REASON_MISLEADING || m.GetNote() != "fix the title" || len(m.GetFlags()) != 0 {
		t.Errorf("owner moderation = %v, want reason and note without screen flags", m)
	}
	for name, ctx := range map[string]context.Context{
		"admin":   typedCtx("admin-1", "user", "listing.read", "admin", "moderation.view"),
		"service": typedCtx("service-ai", "service", "listing.read"),
	} {
		res, err := h.BatchGetListings(ctx, req)
		if err != nil || !slices.Equal(batchIDs(res), req.GetIds()) {
			t.Errorf("%s: ids = %v err = %v, want both", name, batchIDs(res), err)
		}
	}
}

func TestBatchGetListingsBounds(t *testing.T) {
	h, repo := batchFixture(t)
	anon := typedCtx("anonymous", "anonymous", "listing.read")
	ids := make([]string, 0, 101)
	for i := range 101 {
		ids = append(ids, fmt.Sprintf("x-%d", i))
	}
	if _, err := h.BatchGetListings(anon, &listingv1.BatchGetListingsRequest{Ids: ids[:100]}); err != nil {
		t.Errorf("100 ids: %v", err)
	}
	if _, err := h.BatchGetListings(anon, &listingv1.BatchGetListingsRequest{Ids: ids}); code(err) != codes.InvalidArgument {
		t.Errorf("101 ids: %v, want InvalidArgument", err)
	}
	res, err := h.BatchGetListings(anon, &listingv1.BatchGetListingsRequest{})
	if err != nil || len(res.GetListings()) != 0 {
		t.Errorf("no ids: %v, %v, want an empty answer", res, err)
	}
	if repo.batches != 1 {
		t.Errorf("store batches = %d, want 1 (only the call with 100 ids)", repo.batches)
	}
}

func TestBatchGetListingsRepeatedIDAndDescription(t *testing.T) {
	h, _ := batchFixture(t)
	anon := typedCtx("anonymous", "anonymous", "listing.read")
	res, err := h.BatchGetListings(anon, &listingv1.BatchGetListingsRequest{Ids: []string{"pub-1", "", "pub-1"}})
	if err != nil {
		t.Fatalf("BatchGetListings: %v", err)
	}
	if got := batchIDs(res); !slices.Equal(got, []string{"pub-1"}) {
		t.Fatalf("ids = %v, want pub-1 once", got)
	}
	l := res.GetListings()[0]
	if l.GetDescription() != "" {
		t.Errorf("description = %q, want empty", l.GetDescription())
	}
	if l.GetTitle() != "Title pub-1" || len(l.GetVariants()) != 1 {
		t.Errorf("listing = %v, want its title and variant", l)
	}
}

func TestListListingsMalformedCursor(t *testing.T) {
	h, _ := batchFixture(t)
	anon := typedCtx("anonymous", "anonymous", "listing.read")
	_, err := h.ListListings(anon, &listingv1.ListListingsRequest{Page: &commonv1.PageRequest{Cursor: "pub-1"}})
	if code(err) != codes.InvalidArgument {
		t.Fatalf("listing id as cursor: %v, want InvalidArgument", err)
	}
}
