package rpc_test

import (
	"context"
	"fmt"
	"reflect"
	"strings"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/rpc"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

type offerWriter struct {
	*storetest.InMemoryTxWriter
	calls   []string
	answers map[string]store.OfferStatus
}

func (w *offerWriter) UpdateOffers(_ context.Context, sellerID, key, listingID string, items []store.OfferItem, _ store.EnqueueFn) ([]store.OfferResult, error) {
	out := make([]store.OfferResult, len(items))
	for i, item := range items {
		w.calls = append(w.calls, fmt.Sprintf("%s %s %s/%s invalid=%v", sellerID, key, listingID, item.VariantID, item.Invalid))
		st := w.answers[listingID]
		if item.Invalid {
			st = store.OfferInvalid
		}
		out[i] = store.OfferResult{VariantID: item.VariantID, Status: st, Price: 7, Stock: 8}
	}
	return out, nil
}

func offerHandler(answers map[string]store.OfferStatus) (*rpc.ListingHandler, *offerWriter) {
	repo := storetest.NewInMemoryListingRepository()
	w := &offerWriter{InMemoryTxWriter: storetest.NewInMemoryTxWriter(repo), answers: answers}
	return rpc.NewListingHandler(listing.NewListingServiceWithOutbox(repo, w), nil, nil), w
}

func offer(listingID, variantID string, price int64) *listingv1.OfferUpdate {
	return &listingv1.OfferUpdate{ListingId: listingID, VariantId: variantID, Price: &listingv1.PriceChange{Price: price, ExpectedPrice: 1}}
}

func offerCall(updates ...*listingv1.OfferUpdate) *listingv1.BatchUpdateOffersRequest {
	return &listingv1.BatchUpdateOffersRequest{IdempotencyKey: "key", Updates: updates}
}

func TestBatchUpdateOffersAnswersInTheOrderOfTheRequest(t *testing.T) {
	h, w := offerHandler(map[string]store.OfferStatus{
		"a": store.OfferOK, "b": store.OfferConflict, "c": store.OfferStockBelowZero, "d": store.OfferLocked, "e": store.OfferNotFound, "f": store.OfferNotApplied,
	})
	resp, err := h.BatchUpdateOffers(ownerCtx(), offerCall(offer("b", "", 5), offer("a", "v1", 5), offer("c", "", 5), offer("a", "", 5), offer("d", "", 5), offer("e", "", 5), offer("f", "", 5)))
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, r := range resp.GetResults() {
		got = append(got, fmt.Sprintf("%s/%s %s %d %d", r.GetListingId(), r.GetVariantId(), strings.TrimPrefix(r.GetStatus().String(), "OFFER_UPDATE_STATUS_"), r.GetPrice(), r.GetStock()))
	}
	want := []string{"b/ CONFLICT 7 8", "a/v1 OK 7 8", "c/ STOCK_BELOW_ZERO 7 8", "a/ OK 7 8", "d/ LOCKED 7 8", "e/ NOT_FOUND 7 8", "f/ NOT_APPLIED 7 8"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("results = %q, want %q", got, want)
	}
	if want := []string{"seller-a key b/ invalid=false", "seller-a key a/v1 invalid=false", "seller-a key a/ invalid=false"}; !reflect.DeepEqual(w.calls[:3], want) {
		t.Errorf("writes = %q, want the two updates of a together: %q", w.calls[:3], want)
	}
}

func TestBatchUpdateOffersMarksInvalidUpdates(t *testing.T) {
	h, _ := offerHandler(map[string]store.OfferStatus{"ok": store.OfferOK})
	const highest = 1_000_000_000_000
	updates := []*listingv1.OfferUpdate{
		offer("zero", "", 0), offer("over", "", highest+1), offer("variant-over", "v", highest+1), offer("variant-below", "v", -1),
		{ListingId: "empty"}, {ListingId: "no-delta", Stock: &listingv1.StockChange{ExpectedStock: 3}},
		offer("ok", "", highest), offer("ok", "v", 0), {ListingId: "ok", VariantId: "w", Stock: &listingv1.StockChange{Delta: -1}},
	}
	resp, err := h.BatchUpdateOffers(ownerCtx(), offerCall(updates...))
	if err != nil {
		t.Fatal(err)
	}
	for i, r := range resp.GetResults() {
		want := listingv1.OfferUpdateStatus_OFFER_UPDATE_STATUS_INVALID
		if r.GetListingId() == "ok" {
			want = listingv1.OfferUpdateStatus_OFFER_UPDATE_STATUS_OK
		}
		if r.GetStatus() != want {
			t.Errorf("result %d of %s = %v, want %v", i, r.GetListingId(), r.GetStatus(), want)
		}
	}
}

func TestBatchUpdateOffersRefusesAMalformedCall(t *testing.T) {
	many := make([]*listingv1.OfferUpdate, 51)
	for i := range many {
		many[i] = offer(fmt.Sprint(i), "", 5)
	}
	noKey, longKey := offerCall(offer("a", "", 5)), offerCall(offer("a", "", 5))
	noKey.IdempotencyKey, longKey.IdempotencyKey = " ", strings.Repeat("k", 65)
	for name, req := range map[string]*listingv1.BatchUpdateOffersRequest{
		"no update": offerCall(), "51 updates": offerCall(many...), "no listing id": offerCall(offer("", "v", 5)),
		"the same row twice": offerCall(offer("a", "v", 5), offer("a", "", 5), offer("a", "v", 6)),
		"no key":             noKey, "long key": longKey,
	} {
		h, w := offerHandler(nil)
		if _, err := h.BatchUpdateOffers(ownerCtx(), req); status.Code(err) != codes.InvalidArgument || len(w.calls) != 0 {
			t.Errorf("%s: err = %v with %d writes, want InvalidArgument and none", name, err, len(w.calls))
		}
	}
	h, w := offerHandler(map[string]store.OfferStatus{})
	if _, err := h.BatchUpdateOffers(ownerCtx(), offerCall(many[:50]...)); err != nil || len(w.calls) != 50 {
		t.Errorf("50 updates: err = %v with %d writes", err, len(w.calls))
	}
}

func TestBatchUpdateOffersNeedsTheWriteScope(t *testing.T) {
	h, w := offerHandler(nil)
	if _, err := h.BatchUpdateOffers(typedCtx("buyer", "user", "listing.read"), offerCall()); status.Code(err) != codes.PermissionDenied || len(w.calls) != 0 {
		t.Errorf("err = %v, want PermissionDenied before the call is checked", err)
	}
	if _, err := h.BatchUpdateOffers(adminCtx(), offerCall(offer("a", "", 5))); err != nil || !strings.HasPrefix(w.calls[0], "admin-1 ") {
		t.Errorf("an admin writes as the owner admin-1, got %v (%v)", w.calls, err)
	}
}
