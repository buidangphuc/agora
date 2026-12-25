package edge

import (
	"context"

	"connectrpc.com/connect"

	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1/promotionv1connect"
)

type XuForwarder struct {
	promotionv1connect.UnimplementedXuServiceHandler
	client promotionv1.XuServiceClient
	edge   *Edge
}

func NewXuForwarder(client promotionv1.XuServiceClient, edge *Edge) *XuForwarder {
	return &XuForwarder{client: client, edge: edge}
}

func (f *XuForwarder) CheckIn(
	ctx context.Context,
	req *connect.Request[promotionv1.CheckInRequest],
) (*connect.Response[promotionv1.CheckInResponse], error) {
	if err := requireAuthenticated(ctx); err != nil {
		return nil, err
	}
	var out *promotionv1.CheckInResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CheckIn(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *XuForwarder) GetMyXu(
	ctx context.Context,
	req *connect.Request[promotionv1.GetMyXuRequest],
) (*connect.Response[promotionv1.GetMyXuResponse], error) {
	if err := requireAuthenticated(ctx); err != nil {
		return nil, err
	}
	var out *promotionv1.GetMyXuResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetMyXu(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *XuForwarder) ListMyXuEntries(
	ctx context.Context,
	req *connect.Request[promotionv1.ListMyXuEntriesRequest],
) (*connect.Response[promotionv1.ListMyXuEntriesResponse], error) {
	if err := requireAuthenticated(ctx); err != nil {
		return nil, err
	}
	var out *promotionv1.ListMyXuEntriesResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListMyXuEntries(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *XuForwarder) GetXuLiability(
	ctx context.Context,
	req *connect.Request[promotionv1.GetXuLiabilityRequest],
) (*connect.Response[promotionv1.GetXuLiabilityResponse], error) {
	var out *promotionv1.GetXuLiabilityResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetXuLiability(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}
