package edge

import (
	"context"

	"connectrpc.com/connect"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1/engagementv1connect"
)

// EngagementForwarder forwards favorites + view/stats + review calls to the engagement service.
type EngagementForwarder struct {
	engagementv1connect.UnimplementedEngagementServiceHandler
	client engagementv1.EngagementServiceClient
	edge   *Edge
}

func NewEngagementForwarder(client engagementv1.EngagementServiceClient, edge *Edge) *EngagementForwarder {
	return &EngagementForwarder{client: client, edge: edge}
}

func (f *EngagementForwarder) AddFavorite(
	ctx context.Context, req *connect.Request[engagementv1.AddFavoriteRequest],
) (*connect.Response[engagementv1.AddFavoriteResponse], error) {
	var out *engagementv1.AddFavoriteResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.AddFavorite(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) RemoveFavorite(
	ctx context.Context, req *connect.Request[engagementv1.RemoveFavoriteRequest],
) (*connect.Response[engagementv1.RemoveFavoriteResponse], error) {
	var out *engagementv1.RemoveFavoriteResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.RemoveFavorite(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) IsFavorite(
	ctx context.Context, req *connect.Request[engagementv1.IsFavoriteRequest],
) (*connect.Response[engagementv1.IsFavoriteResponse], error) {
	var out *engagementv1.IsFavoriteResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.IsFavorite(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) ListFavorites(
	ctx context.Context, req *connect.Request[engagementv1.ListFavoritesRequest],
) (*connect.Response[engagementv1.ListFavoritesResponse], error) {
	var out *engagementv1.ListFavoritesResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListFavorites(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

// RecordView increments a counter — treat as a write (no retry to avoid double count).
func (f *EngagementForwarder) RecordView(
	ctx context.Context, req *connect.Request[engagementv1.RecordViewRequest],
) (*connect.Response[engagementv1.RecordViewResponse], error) {
	var out *engagementv1.RecordViewResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.RecordView(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) GetRecentlyViewed(
	ctx context.Context, req *connect.Request[engagementv1.GetRecentlyViewedRequest],
) (*connect.Response[engagementv1.GetRecentlyViewedResponse], error) {
	var out *engagementv1.GetRecentlyViewedResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetRecentlyViewed(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) GetListingStats(
	ctx context.Context, req *connect.Request[engagementv1.GetListingStatsRequest],
) (*connect.Response[engagementv1.GetListingStatsResponse], error) {
	var out *engagementv1.GetListingStatsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetListingStats(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

// ── Loyalty / Check-in ──

func (f *EngagementForwarder) CheckIn(
	ctx context.Context, req *connect.Request[engagementv1.CheckInRequest],
) (*connect.Response[engagementv1.CheckInResponse], error) {
	var out *engagementv1.CheckInResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CheckIn(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) GetLoyalty(
	ctx context.Context, req *connect.Request[engagementv1.GetLoyaltyRequest],
) (*connect.Response[engagementv1.GetLoyaltyResponse], error) {
	var out *engagementv1.GetLoyaltyResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetLoyalty(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

// ── Listing reports ──

func (f *EngagementForwarder) CreateReport(
	ctx context.Context, req *connect.Request[engagementv1.CreateReportRequest],
) (*connect.Response[engagementv1.CreateReportResponse], error) {
	var out *engagementv1.CreateReportResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CreateReport(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) ListReports(
	ctx context.Context, req *connect.Request[engagementv1.ListReportsRequest],
) (*connect.Response[engagementv1.ListReportsResponse], error) {
	var out *engagementv1.ListReportsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListReports(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) ResolveReport(
	ctx context.Context, req *connect.Request[engagementv1.ResolveReportRequest],
) (*connect.Response[engagementv1.ResolveReportResponse], error) {
	var out *engagementv1.ResolveReportResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ResolveReport(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}
