package edge

import (
	"context"

	"connectrpc.com/connect"

	promotionv1 "github.com/buidangphuc/team-gateway/generated/platform/promotion/v1"
	"github.com/buidangphuc/team-gateway/generated/platform/promotion/v1/promotionv1connect"
)

// ── SubscriptionService (seller subscription plans + entitlements) ──

type SubscriptionForwarder struct {
	promotionv1connect.UnimplementedSubscriptionServiceHandler
	client promotionv1.SubscriptionServiceClient
	edge   *Edge
}

func NewSubscriptionForwarder(client promotionv1.SubscriptionServiceClient, edge *Edge) *SubscriptionForwarder {
	return &SubscriptionForwarder{client: client, edge: edge}
}

func (f *SubscriptionForwarder) ListPlans(
	ctx context.Context,
	req *connect.Request[promotionv1.ListPlansRequest],
) (*connect.Response[promotionv1.ListPlansResponse], error) {
	var out *promotionv1.ListPlansResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListPlans(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *SubscriptionForwarder) Subscribe(
	ctx context.Context,
	req *connect.Request[promotionv1.SubscribeRequest],
) (*connect.Response[promotionv1.SubscribeResponse], error) {
	var out *promotionv1.SubscribeResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.Subscribe(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *SubscriptionForwarder) GetEntitlements(
	ctx context.Context,
	req *connect.Request[promotionv1.GetEntitlementsRequest],
) (*connect.Response[promotionv1.GetEntitlementsResponse], error) {
	var out *promotionv1.GetEntitlementsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetEntitlements(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *SubscriptionForwarder) GetMySubscription(
	ctx context.Context,
	req *connect.Request[promotionv1.GetMySubscriptionRequest],
) (*connect.Response[promotionv1.GetMySubscriptionResponse], error) {
	if err := requireAuthenticated(ctx); err != nil {
		return nil, err
	}
	var out *promotionv1.GetMySubscriptionResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetMySubscription(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *SubscriptionForwarder) CancelSubscription(
	ctx context.Context,
	req *connect.Request[promotionv1.CancelSubscriptionRequest],
) (*connect.Response[promotionv1.CancelSubscriptionResponse], error) {
	if err := requireAuthenticated(ctx); err != nil {
		return nil, err
	}
	var out *promotionv1.CancelSubscriptionResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CancelSubscription(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}
