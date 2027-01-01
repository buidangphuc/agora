package edge

import (
	"context"

	"connectrpc.com/connect"

	analyticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/analytics/v1/analyticsv1connect"
)

// AnalyticsQueryForwarder forwards seller-dashboard read-model queries to
// the analytics service's AnalyticsQueryService. Every RPC is read-only.
type AnalyticsQueryForwarder struct {
	analyticsv1connect.UnimplementedAnalyticsQueryServiceHandler
	client analyticsv1.AnalyticsQueryServiceClient
	edge   *Edge
}

func NewAnalyticsQueryForwarder(client analyticsv1.AnalyticsQueryServiceClient, edge *Edge) *AnalyticsQueryForwarder {
	return &AnalyticsQueryForwarder{client: client, edge: edge}
}

func (f *AnalyticsQueryForwarder) GetSellerFunnel(
	ctx context.Context,
	req *connect.Request[analyticsv1.GetSellerFunnelRequest],
) (*connect.Response[analyticsv1.GetSellerFunnelResponse], error) {
	var out *analyticsv1.GetSellerFunnelResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetSellerFunnel(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AnalyticsQueryForwarder) GetRevenueBreakdown(
	ctx context.Context,
	req *connect.Request[analyticsv1.GetRevenueBreakdownRequest],
) (*connect.Response[analyticsv1.GetRevenueBreakdownResponse], error) {
	var out *analyticsv1.GetRevenueBreakdownResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetRevenueBreakdown(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AnalyticsQueryForwarder) GetDemandForecast(
	ctx context.Context,
	req *connect.Request[analyticsv1.GetDemandForecastRequest],
) (*connect.Response[analyticsv1.GetDemandForecastResponse], error) {
	var out *analyticsv1.GetDemandForecastResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetDemandForecast(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AnalyticsQueryForwarder) GetStockReport(
	ctx context.Context,
	req *connect.Request[analyticsv1.GetStockReportRequest],
) (*connect.Response[analyticsv1.GetStockReportResponse], error) {
	var out *analyticsv1.GetStockReportResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetStockReport(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AnalyticsQueryForwarder) GetTrackingQualityReport(
	ctx context.Context,
	req *connect.Request[analyticsv1.GetTrackingQualityReportRequest],
) (*connect.Response[analyticsv1.GetTrackingQualityReportResponse], error) {
	var out *analyticsv1.GetTrackingQualityReportResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetTrackingQualityReport(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AnalyticsQueryForwarder) GetRecommendationPerformance(
	ctx context.Context,
	req *connect.Request[analyticsv1.GetRecommendationPerformanceRequest],
) (*connect.Response[analyticsv1.GetRecommendationPerformanceResponse], error) {
	var out *analyticsv1.GetRecommendationPerformanceResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetRecommendationPerformance(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AnalyticsQueryForwarder) GetSearchPerformance(
	ctx context.Context,
	req *connect.Request[analyticsv1.GetSearchPerformanceRequest],
) (*connect.Response[analyticsv1.GetSearchPerformanceResponse], error) {
	var out *analyticsv1.GetSearchPerformanceResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetSearchPerformance(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AnalyticsQueryForwarder) GetChannelFunnel(
	ctx context.Context,
	req *connect.Request[analyticsv1.GetChannelFunnelRequest],
) (*connect.Response[analyticsv1.GetChannelFunnelResponse], error) {
	var out *analyticsv1.GetChannelFunnelResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetChannelFunnel(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AnalyticsQueryForwarder) GetRetentionCohorts(
	ctx context.Context,
	req *connect.Request[analyticsv1.GetRetentionCohortsRequest],
) (*connect.Response[analyticsv1.GetRetentionCohortsResponse], error) {
	var out *analyticsv1.GetRetentionCohortsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetRetentionCohorts(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AnalyticsQueryForwarder) GetExperimentReadout(
	ctx context.Context,
	req *connect.Request[analyticsv1.GetExperimentReadoutRequest],
) (*connect.Response[analyticsv1.GetExperimentReadoutResponse], error) {
	var out *analyticsv1.GetExperimentReadoutResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetExperimentReadout(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *AnalyticsQueryForwarder) GetAiSurfaceReport(
	ctx context.Context,
	req *connect.Request[analyticsv1.GetAiSurfaceReportRequest],
) (*connect.Response[analyticsv1.GetAiSurfaceReportResponse], error) {
	var out *analyticsv1.GetAiSurfaceReportResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetAiSurfaceReport(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}
