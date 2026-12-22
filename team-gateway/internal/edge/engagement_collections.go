package edge

import (
	"context"

	"connectrpc.com/connect"

	engagementv1 "github.com/buidangphuc/team-gateway/generated/platform/engagement/v1"
)

// ── Wishlist Collections ──

func (f *EngagementForwarder) CreateCollection(
	ctx context.Context, req *connect.Request[engagementv1.CreateCollectionRequest],
) (*connect.Response[engagementv1.CreateCollectionResponse], error) {
	var out *engagementv1.CreateCollectionResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CreateCollection(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) ListCollections(
	ctx context.Context, req *connect.Request[engagementv1.ListCollectionsRequest],
) (*connect.Response[engagementv1.ListCollectionsResponse], error) {
	var out *engagementv1.ListCollectionsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListCollections(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) AddToCollection(
	ctx context.Context, req *connect.Request[engagementv1.AddToCollectionRequest],
) (*connect.Response[engagementv1.AddToCollectionResponse], error) {
	var out *engagementv1.AddToCollectionResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.AddToCollection(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) RemoveFromCollection(
	ctx context.Context, req *connect.Request[engagementv1.RemoveFromCollectionRequest],
) (*connect.Response[engagementv1.RemoveFromCollectionResponse], error) {
	var out *engagementv1.RemoveFromCollectionResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.RemoveFromCollection(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *EngagementForwarder) ListCollectionItems(
	ctx context.Context, req *connect.Request[engagementv1.ListCollectionItemsRequest],
) (*connect.Response[engagementv1.ListCollectionItemsResponse], error) {
	var out *engagementv1.ListCollectionItemsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListCollectionItems(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}
