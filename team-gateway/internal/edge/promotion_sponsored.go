package edge

import (
	"context"

	"connectrpc.com/connect"

	promotionv1 "github.com/buidangphuc/team-gateway/generated/platform/promotion/v1"
	"github.com/buidangphuc/team-gateway/generated/platform/promotion/v1/promotionv1connect"
)

// ── SponsoredService ──

type SponsoredForwarder struct {
	promotionv1connect.UnimplementedSponsoredServiceHandler
	client promotionv1.SponsoredServiceClient
	edge   *Edge
}

func NewSponsoredForwarder(client promotionv1.SponsoredServiceClient, edge *Edge) *SponsoredForwarder {
	return &SponsoredForwarder{client: client, edge: edge}
}

func (f *SponsoredForwarder) CreateAdCampaign(
	ctx context.Context,
	req *connect.Request[promotionv1.CreateAdCampaignRequest],
) (*connect.Response[promotionv1.CreateAdCampaignResponse], error) {
	var out *promotionv1.CreateAdCampaignResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CreateAdCampaign(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *SponsoredForwarder) ListSponsoredSlots(
	ctx context.Context,
	req *connect.Request[promotionv1.ListSponsoredSlotsRequest],
) (*connect.Response[promotionv1.ListSponsoredSlotsResponse], error) {
	var out *promotionv1.ListSponsoredSlotsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListSponsoredSlots(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *SponsoredForwarder) RecordAdClick(
	ctx context.Context,
	req *connect.Request[promotionv1.RecordAdClickRequest],
) (*connect.Response[promotionv1.RecordAdClickResponse], error) {
	var out *promotionv1.RecordAdClickResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.RecordAdClick(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *SponsoredForwarder) ListMyAdCampaigns(
	ctx context.Context,
	req *connect.Request[promotionv1.ListMyAdCampaignsRequest],
) (*connect.Response[promotionv1.ListMyAdCampaignsResponse], error) {
	if err := requireAuthenticated(ctx); err != nil {
		return nil, err
	}
	var out *promotionv1.ListMyAdCampaignsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListMyAdCampaigns(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *SponsoredForwarder) PauseAdCampaign(
	ctx context.Context,
	req *connect.Request[promotionv1.PauseAdCampaignRequest],
) (*connect.Response[promotionv1.PauseAdCampaignResponse], error) {
	if err := requireAuthenticated(ctx); err != nil {
		return nil, err
	}
	var out *promotionv1.PauseAdCampaignResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.PauseAdCampaign(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *SponsoredForwarder) ResumeAdCampaign(
	ctx context.Context,
	req *connect.Request[promotionv1.ResumeAdCampaignRequest],
) (*connect.Response[promotionv1.ResumeAdCampaignResponse], error) {
	if err := requireAuthenticated(ctx); err != nil {
		return nil, err
	}
	var out *promotionv1.ResumeAdCampaignResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ResumeAdCampaign(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}
