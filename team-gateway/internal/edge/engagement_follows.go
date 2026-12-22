package edge

import (
	"context"

	"connectrpc.com/connect"

	engagementv1 "github.com/buidangphuc/team-gateway/generated/platform/engagement/v1"
)

// ── Seller Follows ──

func (f *EngagementForwarder) FollowSeller(
	ctx context.Context, req *connect.Request[engagementv1.FollowSellerRequest],
) (*connect.Response[engagementv1.FollowSellerResponse], error) {
	var out *engagementv1.FollowSellerResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.FollowSeller(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) UnfollowSeller(
	ctx context.Context, req *connect.Request[engagementv1.UnfollowSellerRequest],
) (*connect.Response[engagementv1.UnfollowSellerResponse], error) {
	var out *engagementv1.UnfollowSellerResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.UnfollowSeller(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) ListFollowedSellers(
	ctx context.Context, req *connect.Request[engagementv1.ListFollowedSellersRequest],
) (*connect.Response[engagementv1.ListFollowedSellersResponse], error) {
	var out *engagementv1.ListFollowedSellersResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListFollowedSellers(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) IsFollowing(
	ctx context.Context, req *connect.Request[engagementv1.IsFollowingRequest],
) (*connect.Response[engagementv1.IsFollowingResponse], error) {
	var out *engagementv1.IsFollowingResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.IsFollowing(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) ListFollowedListings(
	ctx context.Context, req *connect.Request[engagementv1.ListFollowedListingsRequest],
) (*connect.Response[engagementv1.ListFollowedListingsResponse], error) {
	var out *engagementv1.ListFollowedListingsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListFollowedListings(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}
