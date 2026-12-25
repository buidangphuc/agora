package order_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"google.golang.org/grpc"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

type meetingDomain struct {
	*bundleDomain
	expected int32
	arrived  atomic.Int32
	all      chan struct{}
}

func (d *meetingDomain) GetListing(ctx context.Context, req *listingv1.GetListingRequest, opts ...grpc.CallOption) (*listingv1.GetListingResponse, error) {
	if req.GetId() == "lst_a" && d.arrived.Add(1) == d.expected {
		close(d.all)
	}
	select {
	case <-d.all:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	return d.bundleDomain.GetListing(ctx, req, opts...)
}

func TestConcurrentAddsOfOneBundleDiscountTheirWholeQuantity(t *testing.T) {
	const adds, unitDiscount = 8, 30000
	r := newBundleRig(t)
	domain := &meetingDomain{bundleDomain: r.domain, expected: adds, all: make(chan struct{})}
	cart := newCart(t, r.carts, r.orders, domain, nil)

	errs := make([]error, adds)
	var wg sync.WaitGroup
	for i := range adds {
		wg.Go(func() { _, _, errs[i] = cart.AddBundleToCart(t.Context(), "buyer_1", "bnd_ab", 1) })
	}
	wg.Wait()
	for _, err := range errs {
		if err != nil {
			t.Fatal(err)
		}
	}

	items := r.cartOf(t, "buyer_1")
	if len(items) != 2 {
		t.Fatalf("lines = %d, want one per listing of the bundle", len(items))
	}
	for _, it := range items {
		if it.Quantity != adds {
			t.Errorf("%s: quantity = %d, want %d", it.ListingID, it.Quantity, adds)
		}
	}
	if got := discountSum(items); got != adds*unitDiscount {
		t.Errorf("bundle discount = %d for %d bundles, want %d", got, adds, adds*unitDiscount)
	}
}
