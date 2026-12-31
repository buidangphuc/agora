package rpc_test

import (
	"context"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/rpc"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

type recordedAudit struct{ actions []string }

func (a *recordedAudit) WriteAuditEvent(_ context.Context, ev auditx.Event) error {
	a.actions = append(a.actions, ev.Action)
	return nil
}

type wordMatcher string

func (w wordMatcher) Match(text string) []string {
	if strings.Contains(text, string(w)) {
		return []string{string(w)}
	}
	return nil
}

func ownerOnlyFixture(seed ...store.Listing) (*rpc.ListingHandler, *storetest.InMemoryListingRepository, *storetest.InMemoryTxWriter, *recordedAudit) {
	repo := storetest.NewInMemoryListingRepository(seed...)
	txw := storetest.NewInMemoryTxWriter(repo)
	audit := &recordedAudit{}
	svc := listing.NewListingServiceWithOutbox(repo, txw).
		WithAudit(auditx.NewGate(audit, nil)).
		WithScreener(wordMatcher("replica"), nil)
	return rpc.NewListingHandler(svc, nil, nil), repo, txw, audit
}

func ownerOnlyListing(id, st, seller string) store.Listing {
	return store.Listing{ID: id, Title: "orig", Currency: "VND", Price: 100, Status: store.ListingStatus(st), SellerID: seller, Stock: 5}
}

func ownerOnlyUpdate(id, title string, delta int32) *listingv1.UpdateListingRequest {
	return &listingv1.UpdateListingRequest{
		Listing:    &listingv1.Listing{Id: id, Title: title, Currency: "VND", Price: 100},
		StockDelta: delta,
	}
}

func TestAnAdminCannotEditOrDeleteTheListingOfASeller(t *testing.T) {
	h, repo, txw, audit := ownerOnlyFixture(ownerOnlyListing("L-1", "published", "seller-a"))
	ctx := typedCtx("admin-1", "user", append([]string{"listing.read", "listing.write", "admin"}, staffperm.All()...)...)
	_, update := h.UpdateListing(ctx, ownerOnlyUpdate("L-1", "changed", 0))
	_, delta := h.UpdateListing(ctx, ownerOnlyUpdate("L-1", "orig", -2))
	_, deleted := h.DeleteListing(ctx, &listingv1.DeleteListingRequest{Id: "L-1"})
	for name, err := range map[string]error{"update": update, "stock delta": delta, "delete": deleted} {
		if status.Code(err) != codes.PermissionDenied {
			t.Errorf("%s = %v, want permission denied", name, err)
		}
	}
	got, err := repo.Get(t.Context(), "L-1")
	if err != nil || got.Title != "orig" || got.Stock != 5 || got.Status != "published" {
		t.Errorf("listing = %+v, %v, want unchanged", got, err)
	}
	if len(audit.actions) != 0 || len(txw.Rows()) != 0 {
		t.Errorf("audit = %v, events = %d, want none", audit.actions, len(txw.Rows()))
	}
}

func TestAnAdminFollowsTheSellerRulesOnTheOwnListing(t *testing.T) {
	h, repo, _, audit := ownerOnlyFixture(
		ownerOnlyListing("L-pub", "published", "admin-1"),
		ownerOnlyListing("L-ban", "banned", "admin-1"),
	)
	ctx := typedCtx("admin-1", "user", "listing.read", "listing.write", "admin")
	if _, err := h.UpdateListing(ctx, ownerOnlyUpdate("L-pub", "replica", 0)); err != nil {
		t.Fatalf("update of the own published listing: %v", err)
	}
	if got, _ := repo.Get(t.Context(), "L-pub"); got.Status != "pending_review" {
		t.Errorf("status = %q, want pending_review", got.Status)
	}
	_, edit := h.UpdateListing(ctx, ownerOnlyUpdate("L-ban", "changed", 0))
	_, deleted := h.DeleteListing(ctx, &listingv1.DeleteListingRequest{Id: "L-ban"})
	for name, err := range map[string]error{"update": edit, "delete": deleted} {
		if status.Code(err) != codes.FailedPrecondition {
			t.Errorf("%s of the own banned listing = %v, want failed precondition", name, err)
		}
	}
	if len(audit.actions) != 0 {
		t.Errorf("audit = %v, want none", audit.actions)
	}
}
