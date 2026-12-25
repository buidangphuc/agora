package rpc

import (
	"context"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
)

var offerStatuses = map[store.OfferStatus]listingv1.OfferUpdateStatus{
	store.OfferOK:             listingv1.OfferUpdateStatus_OFFER_UPDATE_STATUS_OK,
	store.OfferConflict:       listingv1.OfferUpdateStatus_OFFER_UPDATE_STATUS_CONFLICT,
	store.OfferStockBelowZero: listingv1.OfferUpdateStatus_OFFER_UPDATE_STATUS_STOCK_BELOW_ZERO,
	store.OfferLocked:         listingv1.OfferUpdateStatus_OFFER_UPDATE_STATUS_LOCKED,
	store.OfferNotFound:       listingv1.OfferUpdateStatus_OFFER_UPDATE_STATUS_NOT_FOUND,
	store.OfferInvalid:        listingv1.OfferUpdateStatus_OFFER_UPDATE_STATUS_INVALID,
	store.OfferNotApplied:     listingv1.OfferUpdateStatus_OFFER_UPDATE_STATUS_NOT_APPLIED,
}

// BatchUpdateOffers changes price and stock of many of the caller's own listings.
func (h *ListingHandler) BatchUpdateOffers(
	ctx context.Context,
	req *listingv1.BatchUpdateOffersRequest,
) (*listingv1.BatchUpdateOffersResponse, error) {
	if _, err := auth.RequireScopes(ctx, "listing.write"); err != nil {
		return nil, err
	}
	ownerID, _ := principalOwner(ctx)
	updates := make([]listing.OfferUpdate, 0, len(req.GetUpdates()))
	for _, u := range req.GetUpdates() {
		update := listing.OfferUpdate{ListingID: u.GetListingId(), OfferItem: store.OfferItem{VariantID: u.GetVariantId()}}
		if p := u.GetPrice(); p != nil {
			update.Price = &store.PriceChange{Price: p.GetPrice(), Expected: p.GetExpectedPrice()}
		}
		if s := u.GetStock(); s != nil {
			update.Stock = &store.StockChange{Delta: s.GetDelta(), Expected: s.GetExpectedStock()}
		}
		updates = append(updates, update)
	}
	results, err := h.svc.UpdateOffers(ctx, ownerID, req.GetIdempotencyKey(), updates,
		h.enqueueListingChanged(ctx, listingv1.ChangeType_CHANGE_TYPE_UPDATED))
	if err != nil {
		return nil, fail(ctx, err)
	}
	wire := make([]*listingv1.OfferResult, len(results))
	for i, r := range results {
		wire[i] = &listingv1.OfferResult{
			ListingId: updates[i].ListingID, VariantId: r.VariantID, Status: offerStatuses[r.Status], Price: r.Price, Stock: r.Stock,
		}
	}
	return &listingv1.BatchUpdateOffersResponse{Results: wire}, nil
}
