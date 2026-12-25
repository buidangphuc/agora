package listing

import (
	"context"
	"errors"
	"strings"
	"unicode/utf8"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
)

const (
	maxOfferUpdates  = 50
	maxOfferKeyRunes = 64
)

var ErrOfferBatchInvalid = errors.New("a batch needs a key of 1 to 64 characters and 1 to 50 updates, each with a listing_id and no pair twice")

// OfferUpdate is one change of a batch.
type OfferUpdate struct {
	ListingID string
	store.OfferItem
}

type offerTx interface {
	UpdateOffers(ctx context.Context, sellerID, key, listingID string, items []store.OfferItem, ev store.EnqueueFn) ([]store.OfferResult, error)
}

// UpdateOffers applies a batch, one transaction per listing, and returns the
// results in the order of the updates. An error leaves the finished listings
// stored under key, so the caller can send the same batch again.
func (s *ListingService) UpdateOffers(ctx context.Context, sellerID, key string, updates []OfferUpdate, enqueue store.EnqueueFn) ([]store.OfferResult, error) {
	if err := validateOfferBatch(key, updates); err != nil {
		return nil, err
	}
	tx, ok := s.tx.(offerTx)
	if !ok {
		return nil, errors.New("offer updates not supported by the transactional writer")
	}
	var order []string
	byListing := map[string][]int{}
	for i, u := range updates {
		if _, seen := byListing[u.ListingID]; !seen {
			order = append(order, u.ListingID)
		}
		byListing[u.ListingID] = append(byListing[u.ListingID], i)
	}
	out := make([]store.OfferResult, len(updates))
	for _, id := range order {
		items := make([]store.OfferItem, 0, len(byListing[id]))
		for _, i := range byListing[id] {
			item := updates[i].OfferItem
			item.Invalid = !validOffer(item)
			items = append(items, item)
		}
		results, err := tx.UpdateOffers(ctx, sellerID, key, id, items, enqueue)
		if err != nil {
			return nil, err
		}
		for n, i := range byListing[id] {
			out[i] = results[n]
		}
	}
	return out, nil
}

func validateOfferBatch(key string, updates []OfferUpdate) error {
	if strings.TrimSpace(key) == "" || utf8.RuneCountInString(key) > maxOfferKeyRunes || len(updates) == 0 || len(updates) > maxOfferUpdates {
		return ErrOfferBatchInvalid
	}
	seen := map[[2]string]bool{}
	for _, u := range updates {
		row := [2]string{u.ListingID, u.VariantID}
		if u.ListingID == "" || seen[row] {
			return ErrOfferBatchInvalid
		}
		seen[row] = true
	}
	return nil
}

func validOffer(item store.OfferItem) bool {
	if item.Price == nil && item.Stock == nil {
		return false
	}
	if item.Stock != nil && item.Stock.Delta == 0 {
		return false
	}
	if item.Price == nil {
		return true
	}
	lowest := int64(1)
	if item.VariantID != "" {
		lowest = 0
	}
	return item.Price.Price >= lowest && item.Price.Price <= maxPrice
}
