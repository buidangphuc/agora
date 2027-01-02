package order_test

import (
	"context"
	"errors"
	"slices"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
)

type tagCart struct {
	*fake.InMemoryCartRepository
	dropped []string
}

func (c *tagCart) AddBundleLines(ctx context.Context, userID string, lines []store.CartItem, discounts func(int32) ([]int64, error)) ([]store.CartItem, error) {
	shares, err := discounts(lines[0].Quantity)
	if err != nil {
		return nil, err
	}
	for i, l := range lines {
		l.BundleDiscount = shares[i]
		if _, err := c.AddItem(ctx, l); err != nil {
			return nil, err
		}
	}
	return c.GetCart(ctx, userID)
}

func (c *tagCart) DropBundleTag(ctx context.Context, userID, bundleID string) ([]store.CartItem, error) {
	c.dropped = append(c.dropped, bundleID)
	return c.GetCart(ctx, userID)
}

type tagRig struct {
	domain *bundleDomain
	orders *fake.InMemoryOrderRepository
	cart   *tagCart
	svc    *order.OrderService
}

func newTagRig(t *testing.T) *tagRig {
	t.Helper()
	r := &tagRig{
		orders: fake.NewInMemoryOrderRepository(),
		cart:   &tagCart{InMemoryCartRepository: fake.NewInMemoryCartRepository()},
		domain: &bundleDomain{
			Domain: upstreamtest.NewDomain(map[string]int32{"a": 5, "b": 5, "c": 5, "d": 5}),
			listings: map[string]*listingv1.Listing{
				"a": pubListing("a", "s1", 100000, 5), "b": pubListing("b", "s1", 50000, 5),
				"c": pubListing("c", "s1", 100000, 5), "d": pubListing("d", "s1", 50000, 5),
			},
			bundles: map[string]*listingv1.Bundle{
				"ab": {Id: "ab", SellerId: "s1", ListingIds: []string{"a", "b"}, BundlePrice: 120000},
				"cd": {Id: "cd", SellerId: "s1", ListingIds: []string{"c", "d"}, BundlePrice: 120000},
			},
			getErr: map[string]error{},
		},
	}
	r.svc = newSvc(t, r.orders, r.cart, nil, r.domain, nil, nil)
	r.tag(t, "ab", "a", "b")
	return r
}

func (r *tagRig) tag(t *testing.T, bundle, first, second string) {
	t.Helper()
	if _, err := r.cart.AddBundleLines(context.Background(), "buyer_1", []store.CartItem{
		{UserID: "buyer_1", ListingID: first, SellerID: "s1", Quantity: 1, UnitPrice: 100000, BundleID: bundle},
		{UserID: "buyer_1", ListingID: second, SellerID: "s1", Quantity: 1, UnitPrice: 50000, BundleID: bundle},
	}, func(int32) ([]int64, error) { return []int64{20000, 10000}, nil }); err != nil {
		t.Fatal(err)
	}
}

func (r *tagRig) checkout() ([]store.Order, error) {
	return r.svc.CreateOrdersFromCart(context.Background(), "buyer_1", addr(), nil, 1, "")
}

func TestUnansweredBundleCheckKeepsTheDiscountAndFailsTheCheckout(t *testing.T) {
	down := status.Error(codes.Unavailable, "listing down")
	for name, breakIt := range map[string]func(*bundleDomain){
		"bundle read":  func(d *bundleDomain) { d.bundleErr = down },
		"listing read": func(d *bundleDomain) { d.getErr["b"] = down },
	} {
		t.Run(name, func(t *testing.T) {
			r := newTagRig(t)
			breakIt(r.domain)

			_, err := r.checkout()

			if status.Code(err) != codes.Unavailable || errors.Is(err, order.ErrPriceChanged) {
				t.Fatalf("err = %v, want the outage and not a price change", err)
			}
			if len(r.cart.dropped) != 0 {
				t.Fatalf("dropped tags = %v, want none", r.cart.dropped)
			}
		})
	}
}

func TestInvalidBundleLosesItsDiscountAtCheckout(t *testing.T) {
	for _, tc := range []struct {
		name    string
		breakIt func(*testing.T, *tagRig)
		want    []string
	}{
		{"deleted bundle", func(_ *testing.T, r *tagRig) { delete(r.domain.bundles, "ab") }, []string{"ab"}},
		{"empty bundle answer", func(_ *testing.T, r *tagRig) { r.domain.bundles["ab"] = nil }, []string{"ab"}},
		{"a third listing", func(_ *testing.T, r *tagRig) {
			r.domain.setBundle("ab", func(b *listingv1.Bundle) { b.ListingIds = append(b.ListingIds, "c") })
		}, []string{"ab"}},
		{"a listing left the bundle", func(_ *testing.T, r *tagRig) {
			r.domain.setBundle("ab", func(b *listingv1.Bundle) { b.ListingIds, b.BundlePrice = []string{"a"}, 80000 })
		}, []string{"ab"}},
		{"only the second of two bundles", func(t *testing.T, r *tagRig) {
			r.tag(t, "cd", "c", "d")
			delete(r.domain.bundles, "cd")
		}, []string{"cd"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			r := newTagRig(t)
			tc.breakIt(t, r)
			if _, err := r.checkout(); !errors.Is(err, order.ErrPriceChanged) {
				t.Fatalf("err = %v, want ErrPriceChanged", err)
			}
			if !slices.Equal(r.cart.dropped, tc.want) {
				t.Fatalf("dropped tags = %v, want %v", r.cart.dropped, tc.want)
			}
		})
	}
}

func TestSoldOutBundleKeepsItsDiscountAndFailsAtTheReservation(t *testing.T) {
	r := newTagRig(t)
	r.domain.setListing("b", func(l *listingv1.Listing) { l.Stock = 0 })
	r.domain.SetStock("b", 0)

	if _, err := r.checkout(); !errors.Is(err, order.ErrInsufficientStock) {
		t.Fatalf("err = %v, want ErrInsufficientStock", err)
	}
	if len(r.cart.dropped) != 0 {
		t.Fatalf("dropped tags = %v, want none", r.cart.dropped)
	}
}

func TestValidBundleIsCheckedOutAtItsPrice(t *testing.T) {
	r := newTagRig(t)
	got, err := r.checkout()
	if err != nil || len(got) != 1 {
		t.Fatalf("checkout = %d orders (%v), want 1", len(got), err)
	}
	if got[0].ItemsSubtotal != 120000 || len(r.cart.dropped) != 0 {
		t.Fatalf("items subtotal %d, dropped tags %v; want 120000 and none", got[0].ItemsSubtotal, r.cart.dropped)
	}
}

func TestADroppedBundleIsToldBeforeAMissingVariant(t *testing.T) {
	r := newTagRig(t)
	r.domain.setListing("a", func(l *listingv1.Listing) { l.Variants = []*listingv1.Variant{{Id: "red"}} })

	if _, err := r.checkout(); !errors.Is(err, order.ErrPriceChanged) {
		t.Fatalf("first checkout err = %v, want ErrPriceChanged", err)
	}
	if !slices.Equal(r.cart.dropped, []string{"ab"}) {
		t.Fatalf("dropped tags = %v, want [ab]", r.cart.dropped)
	}
}
