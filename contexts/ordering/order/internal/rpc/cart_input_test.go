package rpc_test

import (
	"context"
	"reflect"
	"testing"

	"google.golang.org/genproto/googleapis/rpc/errdetails"
	"google.golang.org/grpc"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/upstream/upstreamtest"
	commonv1 "github.com/buidangphuc/agora/packages/go/gen/platform/common/v1"
	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

type missingListings struct {
	*upstreamtest.Domain
	reads int
}

func (d *missingListings) GetListing(context.Context, *listingv1.GetListingRequest, ...grpc.CallOption) (*listingv1.GetListingResponse, error) {
	d.reads++
	return nil, status.Error(codes.NotFound, "listing not found")
}

type cartInputRig struct {
	domain *missingListings
	carts  *fake.InMemoryCartRepository
	h      *rpc.CartHandler
}

func newCartInputRig(t *testing.T) *cartInputRig {
	t.Helper()
	ctx := context.Background()
	r := &cartInputRig{domain: &missingListings{Domain: upstreamtest.NewDomain(nil)}, carts: fake.NewInMemoryCartRepository()}
	orders := fake.NewInMemoryOrderRepository()
	for _, user := range []string{"", "anonymous", "buyer_1"} {
		if _, err := r.carts.AddItem(ctx, store.CartItem{ID: "line_" + user, UserID: user, ListingID: "lst_1", Quantity: 2, UnitPrice: 1000}); err != nil {
			t.Fatal(err)
		}
		if _, err := orders.CreateOrder(ctx, store.Order{Items: oneLine(1), ID: "ord_" + user, BuyerID: user}); err != nil {
			t.Fatal(err)
		}
	}
	r.h = rpc.NewCartHandler(newCart(t, r.carts, orders, r.domain, discardLogger()), discardLogger())
	return r
}

func (r *cartInputRig) lines(t *testing.T) map[string][]store.CartItem {
	t.Helper()
	out := map[string][]store.CartItem{}
	for _, user := range []string{"", "anonymous", "buyer_1"} {
		items, err := r.carts.GetCart(context.Background(), user)
		if err != nil {
			t.Fatal(err)
		}
		out[user] = items
	}
	return out
}

func TestCartCallWithoutAnIDIsRefusedBeforeAnyRead(t *testing.T) {
	buyer := incomingPrincipalCtx("buyer_1", "buyer")
	for name, call := range map[string]func(*rpc.CartHandler) error{
		"AddToCart": func(h *rpc.CartHandler) error {
			_, err := h.AddToCart(buyer, &orderv1.AddToCartRequest{Quantity: 1})
			return err
		},
		"UpdateCartItem": func(h *rpc.CartHandler) error {
			_, err := h.UpdateCartItem(buyer, &orderv1.UpdateCartItemRequest{Quantity: 1})
			return err
		},
		"RemoveFromCart": func(h *rpc.CartHandler) error {
			_, err := h.RemoveFromCart(buyer, &orderv1.RemoveFromCartRequest{})
			return err
		},
		"Reorder": func(h *rpc.CartHandler) error { _, err := h.Reorder(buyer, &orderv1.ReorderRequest{}); return err },
	} {
		t.Run(name, func(t *testing.T) {
			r := newCartInputRig(t)
			if err := call(r.h); status.Code(err) != codes.InvalidArgument {
				t.Errorf("err = %v, want InvalidArgument", err)
			}
			if r.domain.reads != 0 {
				t.Errorf("listing reads = %d, want 0", r.domain.reads)
			}
		})
	}
}

func TestCartNeedsASignedInCaller(t *testing.T) {
	anonymous := withPrincipal(context.Background(), &commonv1.Principal{Id: "anonymous", Type: commonv1.PrincipalType_PRINCIPAL_TYPE_ANONYMOUS})
	for name, call := range map[string]func(context.Context, *rpc.CartHandler, string) error{
		"AddToCart": func(ctx context.Context, h *rpc.CartHandler, _ string) error {
			_, err := h.AddToCart(ctx, &orderv1.AddToCartRequest{ListingId: "lst_1", Quantity: 1})
			return err
		},
		"UpdateCartItem": func(ctx context.Context, h *rpc.CartHandler, user string) error {
			_, err := h.UpdateCartItem(ctx, &orderv1.UpdateCartItemRequest{ItemId: "line_" + user, Quantity: 9})
			return err
		},
		"RemoveFromCart": func(ctx context.Context, h *rpc.CartHandler, user string) error {
			_, err := h.RemoveFromCart(ctx, &orderv1.RemoveFromCartRequest{ItemId: "line_" + user})
			return err
		},
		"ClearCart": func(ctx context.Context, h *rpc.CartHandler, _ string) error {
			_, err := h.ClearCart(ctx, &orderv1.ClearCartRequest{})
			return err
		},
		"Reorder": func(ctx context.Context, h *rpc.CartHandler, user string) error {
			_, err := h.Reorder(ctx, &orderv1.ReorderRequest{OrderId: "ord_" + user})
			return err
		},
	} {
		for _, caller := range []struct {
			name, user string
			ctx        context.Context
		}{{"anonymous", "anonymous", anonymous}, {"no principal", "", context.Background()}} {
			t.Run(name+"/"+caller.name, func(t *testing.T) {
				r := newCartInputRig(t)
				before := r.lines(t)

				err := call(caller.ctx, r.h, caller.user)

				if status.Code(err) != codes.Unauthenticated {
					t.Errorf("err = %v, want Unauthenticated", err)
				}
				if after := r.lines(t); !reflect.DeepEqual(after, before) {
					t.Errorf("carts = %+v, want %+v", after, before)
				}
			})
		}
	}
}

func TestUnknownCartLineOrListingIsNotFoundWithItsReason(t *testing.T) {
	buyer := incomingPrincipalCtx("buyer_1", "buyer")
	r := newCartInputRig(t)
	before := r.lines(t)

	_, err := r.h.UpdateCartItem(buyer, &orderv1.UpdateCartItemRequest{ItemId: "line_nope", Quantity: 1})
	wantRefusal(t, err, codes.NotFound, "cart item not found", "CART_ITEM_NOT_FOUND")
	_, err = r.h.RemoveFromCart(buyer, &orderv1.RemoveFromCartRequest{ItemId: "line_anonymous"})
	wantRefusal(t, err, codes.NotFound, "cart item not found", "CART_ITEM_NOT_FOUND")
	_, err = r.h.AddToCart(buyer, &orderv1.AddToCartRequest{ListingId: "lst_gone", Quantity: 1})
	wantRefusal(t, err, codes.NotFound, "not found", "LISTING_NOT_FOUND")

	if after := r.lines(t); !reflect.DeepEqual(after, before) {
		t.Errorf("carts = %+v, want %+v", after, before)
	}
}

func TestCartLineSetToZeroIsRemoved(t *testing.T) {
	r := newCartInputRig(t)
	resp, err := r.h.UpdateCartItem(incomingPrincipalCtx("buyer_1", "buyer"), &orderv1.UpdateCartItemRequest{ItemId: "line_buyer_1"})
	if err != nil {
		t.Fatal(err)
	}
	if c := resp.GetCart(); len(c.GetItems()) != 0 || c.GetSubtotal() != 0 {
		t.Fatalf("cart = %+v, want empty", c)
	}
}

func wantListing(t *testing.T, err error, listingID string) {
	t.Helper()
	for _, d := range status.Convert(err).Details() {
		if info, ok := d.(*errdetails.ErrorInfo); ok && info.GetMetadata()["listing_id"] == listingID {
			return
		}
	}
	t.Fatalf("no listing_id %s in %v", listingID, status.Convert(err).Details())
}

type variantListings struct{ *upstreamtest.Domain }

func (variantListings) GetListing(_ context.Context, req *listingv1.GetListingRequest, _ ...grpc.CallOption) (*listingv1.GetListingResponse, error) {
	return &listingv1.GetListingResponse{Listing: &listingv1.Listing{
		Id: req.GetId(), ShopId: "shop-1", Variants: []*listingv1.Variant{{Id: "var_red", Name: "red"}},
	}}, nil
}

func TestAListingWithVariantsNeedsAVariant(t *testing.T) {
	buyer := incomingPrincipalCtx("buyer_1", "buyer")
	carts := fake.NewInMemoryCartRepository()
	h := rpc.NewCartHandler(newCart(t, carts, fake.NewInMemoryOrderRepository(), variantListings{upstreamtest.NewDomain(nil)}, discardLogger()), discardLogger())
	for variant, reason := range map[string]string{"": "VARIANT_REQUIRED", "var_gone": "VARIANT_UNKNOWN"} {
		_, err := h.AddToCart(buyer, &orderv1.AddToCartRequest{ListingId: "lst_v", VariantId: variant, Quantity: 1})
		wantReason(t, err, codes.InvalidArgument, reason)
		wantListing(t, err, "lst_v")
	}
	if items, err := carts.GetCart(context.Background(), "buyer_1"); err != nil || len(items) != 0 {
		t.Fatalf("cart = %v, %v, want it empty", items, err)
	}
	if _, err := h.AddToCart(buyer, &orderv1.AddToCartRequest{ListingId: "lst_v", VariantId: "var_red", Quantity: 1}); err != nil {
		t.Fatal(err)
	}
}
