package listing_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/listing"
	"github.com/buidangphuc/agora/contexts/catalog/listing/internal/store/storetest"
)

type offerPurgeRepo struct {
	*storetest.InMemoryListingRepository
	before time.Time
}

func (p *offerPurgeRepo) PurgeOfferResults(_ context.Context, before time.Time) (int, error) {
	p.before = before
	return 1, nil
}

func TestSweepOncePurgesOfferResultsAfterADay(t *testing.T) {
	repo := &offerPurgeRepo{InMemoryListingRepository: storetest.NewInMemoryListingRepository()}
	now := time.Date(2026, 12, 25, 12, 0, 0, 0, time.UTC)
	if _, err := listing.NewReservationSweeper(listing.NewListingService(repo), time.Minute, nil).SweepOnce(t.Context(), now); err != nil {
		t.Fatal(err)
	}
	if want := now.Add(-24 * time.Hour); !repo.before.Equal(want) {
		t.Errorf("purged before %v, want %v", repo.before, want)
	}
}
