package index_test

import (
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/enumtext"
)

func TestTheServedStatusesAreStatusesOfTheContract(t *testing.T) {
	for stored, value := range map[string]listingv1.ListingStatus{
		index.StatusPublished: listingv1.ListingStatus_LISTING_STATUS_PUBLISHED,
		index.StatusDraft:     listingv1.ListingStatus_LISTING_STATUS_DRAFT,
	} {
		if want := enumtext.Of(value); stored != want {
			t.Errorf("status = %q, the contract has %q", stored, want)
		}
	}
}
