package edge

import (
	"context"

	"connectrpc.com/connect"

	logisticsv1 "github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/logistics/v1/logisticsv1connect"
)

type LogisticsForwarder struct {
	logisticsv1connect.UnimplementedLogisticsServiceHandler
	client logisticsv1.LogisticsServiceClient
	edge   *Edge
}

func NewLogisticsForwarder(client logisticsv1.LogisticsServiceClient, edge *Edge) *LogisticsForwarder {
	return &LogisticsForwarder{client: client, edge: edge}
}

func (f *LogisticsForwarder) ListParcels(
	ctx context.Context,
	req *connect.Request[logisticsv1.ListParcelsRequest],
) (*connect.Response[logisticsv1.ListParcelsResponse], error) {
	var out *logisticsv1.ListParcelsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListParcels(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *LogisticsForwarder) GetParcel(
	ctx context.Context,
	req *connect.Request[logisticsv1.GetParcelRequest],
) (*connect.Response[logisticsv1.GetParcelResponse], error) {
	var out *logisticsv1.GetParcelResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetParcel(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *LogisticsForwarder) GetParcelStats(
	ctx context.Context,
	req *connect.Request[logisticsv1.GetParcelStatsRequest],
) (*connect.Response[logisticsv1.GetParcelStatsResponse], error) {
	var out *logisticsv1.GetParcelStatsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetParcelStats(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *LogisticsForwarder) MoveParcel(
	ctx context.Context,
	req *connect.Request[logisticsv1.MoveParcelRequest],
) (*connect.Response[logisticsv1.MoveParcelResponse], error) {
	var out *logisticsv1.MoveParcelResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.MoveParcel(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *LogisticsForwarder) MoveParcels(
	ctx context.Context,
	req *connect.Request[logisticsv1.MoveParcelsRequest],
) (*connect.Response[logisticsv1.MoveParcelsResponse], error) {
	var out *logisticsv1.MoveParcelsResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.MoveParcels(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *LogisticsForwarder) GetTracking(
	ctx context.Context,
	req *connect.Request[logisticsv1.GetTrackingRequest],
) (*connect.Response[logisticsv1.GetTrackingResponse], error) {
	var out *logisticsv1.GetTrackingResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetTracking(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}
