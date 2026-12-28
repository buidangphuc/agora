package edge

import (
	"context"

	"connectrpc.com/connect"

	listingv1 "github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/listing/v1/listingv1connect"
)

// ListingForwarder implements the Connect ListingServiceHandler by forwarding to
// the upstream listing gRPC service.
type ListingForwarder struct {
	listingv1connect.UnimplementedListingServiceHandler
	client listingv1.ListingServiceClient
	edge   *Edge
}

// NewListingForwarder builds the forwarder over an upstream client.
func NewListingForwarder(client listingv1.ListingServiceClient, edge *Edge) *ListingForwarder {
	return &ListingForwarder{client: client, edge: edge}
}

func (f *ListingForwarder) GetListing(
	ctx context.Context,
	req *connect.Request[listingv1.GetListingRequest],
) (*connect.Response[listingv1.GetListingResponse], error) {
	var out *listingv1.GetListingResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetListing(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

// BatchGetListings forwards the listing batch read unchanged (public read, same
// posture as GetListing; the listing service enforces visibility and the 100-id cap).
func (f *ListingForwarder) BatchGetListings(
	ctx context.Context,
	req *connect.Request[listingv1.BatchGetListingsRequest],
) (*connect.Response[listingv1.BatchGetListingsResponse], error) {
	var out *listingv1.BatchGetListingsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.BatchGetListings(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ListingForwarder) ListListings(
	ctx context.Context,
	req *connect.Request[listingv1.ListListingsRequest],
) (*connect.Response[listingv1.ListListingsResponse], error) {
	var out *listingv1.ListListingsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListListings(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ListingForwarder) ListMyListings(
	ctx context.Context,
	req *connect.Request[listingv1.ListMyListingsRequest],
) (*connect.Response[listingv1.ListMyListingsResponse], error) {
	var out *listingv1.ListMyListingsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListMyListings(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ListingForwarder) CreateListing(
	ctx context.Context,
	req *connect.Request[listingv1.CreateListingRequest],
) (*connect.Response[listingv1.CreateListingResponse], error) {
	var out *listingv1.CreateListingResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CreateListing(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ListingForwarder) UpdateListing(
	ctx context.Context,
	req *connect.Request[listingv1.UpdateListingRequest],
) (*connect.Response[listingv1.UpdateListingResponse], error) {
	var out *listingv1.UpdateListingResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.UpdateListing(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ListingForwarder) BatchUpdateOffers(
	ctx context.Context,
	req *connect.Request[listingv1.BatchUpdateOffersRequest],
) (*connect.Response[listingv1.BatchUpdateOffersResponse], error) {
	var out *listingv1.BatchUpdateOffersResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.BatchUpdateOffers(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ListingForwarder) DeleteListing(
	ctx context.Context,
	req *connect.Request[listingv1.DeleteListingRequest],
) (*connect.Response[listingv1.DeleteListingResponse], error) {
	var out *listingv1.DeleteListingResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.DeleteListing(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ListingForwarder) GetImageUploadUrl( //nolint:revive // bound to generated interface
	ctx context.Context,
	req *connect.Request[listingv1.GetImageUploadUrlRequest],
) (*connect.Response[listingv1.GetImageUploadUrlResponse], error) {
	var out *listingv1.GetImageUploadUrlResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetImageUploadUrl(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ListingForwarder) ListCategories(
	ctx context.Context,
	req *connect.Request[listingv1.ListCategoriesRequest],
) (*connect.Response[listingv1.ListCategoriesResponse], error) {
	var out *listingv1.ListCategoriesResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListCategories(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ListingForwarder) GetCategory(
	ctx context.Context,
	req *connect.Request[listingv1.GetCategoryRequest],
) (*connect.Response[listingv1.GetCategoryResponse], error) {
	var out *listingv1.GetCategoryResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetCategory(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

// ReserveStock and ReleaseStock are intentionally NOT forwarded: they are
// internal service-to-service RPCs called by the order service over gRPC with a service
// principal, never by a browser. The embedded UnimplementedListingServiceHandler
// answers `unimplemented` (HTTP 501) for every caller at the edge.

// ── Storefront ──

func (f *ListingForwarder) UpsertStorefront(
	ctx context.Context,
	req *connect.Request[listingv1.UpsertStorefrontRequest],
) (*connect.Response[listingv1.UpsertStorefrontResponse], error) {
	var out *listingv1.UpsertStorefrontResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.UpsertStorefront(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ListingForwarder) GetStorefront(
	ctx context.Context,
	req *connect.Request[listingv1.GetStorefrontRequest],
) (*connect.Response[listingv1.GetStorefrontResponse], error) {
	var out *listingv1.GetStorefrontResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetStorefront(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

// BatchGetStorefronts forwards the shop-name batch read unchanged (public read,
// same posture as GetStorefront; the listing service enforces the scope and the 100-id cap).
func (f *ListingForwarder) BatchGetStorefronts(
	ctx context.Context,
	req *connect.Request[listingv1.BatchGetStorefrontsRequest],
) (*connect.Response[listingv1.BatchGetStorefrontsResponse], error) {
	var out *listingv1.BatchGetStorefrontsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.BatchGetStorefronts(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

// ── Featured products ──

func (f *ListingForwarder) SetFeaturedListings(
	ctx context.Context,
	req *connect.Request[listingv1.SetFeaturedListingsRequest],
) (*connect.Response[listingv1.SetFeaturedListingsResponse], error) {
	var out *listingv1.SetFeaturedListingsResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.SetFeaturedListings(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ListingForwarder) ListFeaturedListings(
	ctx context.Context,
	req *connect.Request[listingv1.ListFeaturedListingsRequest],
) (*connect.Response[listingv1.ListFeaturedListingsResponse], error) {
	var out *listingv1.ListFeaturedListingsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListFeaturedListings(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

// ── Bundles ──

func (f *ListingForwarder) CreateBundle(
	ctx context.Context,
	req *connect.Request[listingv1.CreateBundleRequest],
) (*connect.Response[listingv1.CreateBundleResponse], error) {
	var out *listingv1.CreateBundleResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CreateBundle(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ListingForwarder) GetBundle(
	ctx context.Context,
	req *connect.Request[listingv1.GetBundleRequest],
) (*connect.Response[listingv1.GetBundleResponse], error) {
	var out *listingv1.GetBundleResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetBundle(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ListingForwarder) ListBundlesBySeller(
	ctx context.Context,
	req *connect.Request[listingv1.ListBundlesBySellerRequest],
) (*connect.Response[listingv1.ListBundlesBySellerResponse], error) {
	var out *listingv1.ListBundlesBySellerResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListBundlesBySeller(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

// ── Moderation (admin scope enforced by adminProcedures) ──

func (f *ListingForwarder) ModerateListing(
	ctx context.Context,
	req *connect.Request[listingv1.ModerateListingRequest],
) (*connect.Response[listingv1.ModerateListingResponse], error) {
	var out *listingv1.ModerateListingResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ModerateListing(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ListingForwarder) ListModerationQueue(
	ctx context.Context,
	req *connect.Request[listingv1.ListModerationQueueRequest],
) (*connect.Response[listingv1.ListModerationQueueResponse], error) {
	var out *listingv1.ListModerationQueueResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListModerationQueue(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}
