package edge

import (
	"context"

	"connectrpc.com/connect"

	engagementv1 "github.com/buidangphuc/agora/packages/go/gen/platform/engagement/v1"
)

// ── Picture uploads ──

func (f *EngagementForwarder) CreatePictureUpload(
	ctx context.Context, req *connect.Request[engagementv1.CreatePictureUploadRequest],
) (*connect.Response[engagementv1.CreatePictureUploadResponse], error) {
	var out *engagementv1.CreatePictureUploadResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CreatePictureUpload(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

// ── Disputes ──

func (f *EngagementForwarder) CreateDispute(
	ctx context.Context, req *connect.Request[engagementv1.CreateDisputeRequest],
) (*connect.Response[engagementv1.CreateDisputeResponse], error) {
	var out *engagementv1.CreateDisputeResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CreateDispute(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) GetDispute(
	ctx context.Context, req *connect.Request[engagementv1.GetDisputeRequest],
) (*connect.Response[engagementv1.GetDisputeResponse], error) {
	var out *engagementv1.GetDisputeResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetDispute(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) ResolveDispute(
	ctx context.Context, req *connect.Request[engagementv1.ResolveDisputeRequest],
) (*connect.Response[engagementv1.ResolveDisputeResponse], error) {
	var out *engagementv1.ResolveDisputeResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ResolveDispute(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) ListOrderDisputes(
	ctx context.Context, req *connect.Request[engagementv1.ListOrderDisputesRequest],
) (*connect.Response[engagementv1.ListOrderDisputesResponse], error) {
	var out *engagementv1.ListOrderDisputesResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListOrderDisputes(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) ListDisputes(
	ctx context.Context, req *connect.Request[engagementv1.ListDisputesRequest],
) (*connect.Response[engagementv1.ListDisputesResponse], error) {
	var out *engagementv1.ListDisputesResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListDisputes(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}
