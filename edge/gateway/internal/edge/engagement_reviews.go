package edge

import (
	"context"

	"connectrpc.com/connect"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
)

func (f *EngagementForwarder) HideReview(
	ctx context.Context, req *connect.Request[engagementv1.HideReviewRequest],
) (*connect.Response[engagementv1.HideReviewResponse], error) {
	var out *engagementv1.HideReviewResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.HideReview(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) UnhideReview(
	ctx context.Context, req *connect.Request[engagementv1.UnhideReviewRequest],
) (*connect.Response[engagementv1.UnhideReviewResponse], error) {
	var out *engagementv1.UnhideReviewResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.UnhideReview(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) ListHiddenReviews(
	ctx context.Context, req *connect.Request[engagementv1.ListHiddenReviewsRequest],
) (*connect.Response[engagementv1.ListHiddenReviewsResponse], error) {
	var out *engagementv1.ListHiddenReviewsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListHiddenReviews(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

// ── Reviews & Ratings ──

func (f *EngagementForwarder) CreateReview(
	ctx context.Context, req *connect.Request[engagementv1.CreateReviewRequest],
) (*connect.Response[engagementv1.CreateReviewResponse], error) {
	var out *engagementv1.CreateReviewResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CreateReview(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) ReplyToReview(
	ctx context.Context, req *connect.Request[engagementv1.ReplyToReviewRequest],
) (*connect.Response[engagementv1.ReplyToReviewResponse], error) {
	var out *engagementv1.ReplyToReviewResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ReplyToReview(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) ListReviews(
	ctx context.Context, req *connect.Request[engagementv1.ListReviewsRequest],
) (*connect.Response[engagementv1.ListReviewsResponse], error) {
	var out *engagementv1.ListReviewsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListReviews(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) GetListingRatingSummary(
	ctx context.Context, req *connect.Request[engagementv1.GetListingRatingSummaryRequest],
) (*connect.Response[engagementv1.GetListingRatingSummaryResponse], error) {
	var out *engagementv1.GetListingRatingSummaryResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetListingRatingSummary(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) MarkReviewHelpful(
	ctx context.Context, req *connect.Request[engagementv1.MarkReviewHelpfulRequest],
) (*connect.Response[engagementv1.MarkReviewHelpfulResponse], error) {
	var out *engagementv1.MarkReviewHelpfulResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.MarkReviewHelpful(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) GetShopRatingSummary(
	ctx context.Context, req *connect.Request[engagementv1.GetShopRatingSummaryRequest],
) (*connect.Response[engagementv1.GetShopRatingSummaryResponse], error) {
	var out *engagementv1.GetShopRatingSummaryResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetShopRatingSummary(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}
