package edge

import (
	"context"

	"connectrpc.com/connect"

	promotionv1 "github.com/buidangphuc/team-gateway/generated/platform/promotion/v1"
	"github.com/buidangphuc/team-gateway/generated/platform/promotion/v1/promotionv1connect"
)

// ── FlashSaleService ──

type FlashSaleForwarder struct {
	promotionv1connect.UnimplementedFlashSaleServiceHandler
	client promotionv1.FlashSaleServiceClient
	edge   *Edge
}

func NewFlashSaleForwarder(client promotionv1.FlashSaleServiceClient, edge *Edge) *FlashSaleForwarder {
	return &FlashSaleForwarder{client: client, edge: edge}
}

func (f *FlashSaleForwarder) CreateCampaign(
	ctx context.Context,
	req *connect.Request[promotionv1.CreateCampaignRequest],
) (*connect.Response[promotionv1.CreateCampaignResponse], error) {
	var out *promotionv1.CreateCampaignResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CreateCampaign(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *FlashSaleForwarder) GetActiveFlashSale(
	ctx context.Context,
	req *connect.Request[promotionv1.GetActiveFlashSaleRequest],
) (*connect.Response[promotionv1.GetActiveFlashSaleResponse], error) {
	var out *promotionv1.GetActiveFlashSaleResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetActiveFlashSale(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *FlashSaleForwarder) ListActiveCampaigns(
	ctx context.Context,
	req *connect.Request[promotionv1.ListActiveCampaignsRequest],
) (*connect.Response[promotionv1.ListActiveCampaignsResponse], error) {
	var out *promotionv1.ListActiveCampaignsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListActiveCampaigns(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *FlashSaleForwarder) GetFlashSaleStock(
	ctx context.Context,
	req *connect.Request[promotionv1.GetFlashSaleStockRequest],
) (*connect.Response[promotionv1.GetFlashSaleStockResponse], error) {
	var out *promotionv1.GetFlashSaleStockResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetFlashSaleStock(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *FlashSaleForwarder) ListCampaigns(
	ctx context.Context,
	req *connect.Request[promotionv1.ListCampaignsRequest],
) (*connect.Response[promotionv1.ListCampaignsResponse], error) {
	var out *promotionv1.ListCampaignsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListCampaigns(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *FlashSaleForwarder) CancelCampaign(
	ctx context.Context,
	req *connect.Request[promotionv1.CancelCampaignRequest],
) (*connect.Response[promotionv1.CancelCampaignResponse], error) {
	var out *promotionv1.CancelCampaignResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CancelCampaign(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *FlashSaleForwarder) UpdateCampaign(
	ctx context.Context,
	req *connect.Request[promotionv1.UpdateCampaignRequest],
) (*connect.Response[promotionv1.UpdateCampaignResponse], error) {
	var out *promotionv1.UpdateCampaignResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.UpdateCampaign(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *FlashSaleForwarder) ListMyCampaigns(
	ctx context.Context,
	req *connect.Request[promotionv1.ListMyCampaignsRequest],
) (*connect.Response[promotionv1.ListMyCampaignsResponse], error) {
	if err := requireAuthenticated(ctx); err != nil {
		return nil, err
	}
	var out *promotionv1.ListMyCampaignsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListMyCampaigns(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *FlashSaleForwarder) CancelMyCampaign(
	ctx context.Context,
	req *connect.Request[promotionv1.CancelMyCampaignRequest],
) (*connect.Response[promotionv1.CancelMyCampaignResponse], error) {
	if err := requireAuthenticated(ctx); err != nil {
		return nil, err
	}
	var out *promotionv1.CancelMyCampaignResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CancelMyCampaign(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}
