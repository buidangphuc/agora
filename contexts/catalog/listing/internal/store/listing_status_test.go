package store_test

import (
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

func TestTheStoredStatusesAreTheStatusesOfTheContract(t *testing.T) {
	stored := []store.ListingStatus{
		store.StatusDraft, store.StatusPublished, store.StatusRejected,
		store.StatusPendingReview, store.StatusBanned, store.StatusHeld,
	}
	var contract []store.ListingStatus
	values := listingv1.ListingStatus(0).Descriptor().Values()
	for i := range values.Len() {
		value := listingv1.ListingStatus(values.Get(i).Number())
		if value == listingv1.ListingStatus_LISTING_STATUS_UNSPECIFIED || value == listingv1.ListingStatus_LISTING_STATUS_DELETED {
			continue
		}
		contract = append(contract, store.ListingStatus(enumtext.Of(value)))
	}
	if !slices.Equal(stored, contract) {
		t.Errorf("stored statuses = %q, the contract has %q", stored, contract)
	}
}
