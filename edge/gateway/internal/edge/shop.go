package edge

import (
	"context"

	"connectrpc.com/connect"

	shopv1 "github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/shop/v1/shopv1connect"
)

// ShopForwarder forwards the shop RPCs to the shop service. ImportShop is not
// implemented here, so the edge answers it 501.
type ShopForwarder struct {
	shopv1connect.UnimplementedShopServiceHandler
	client shopv1.ShopServiceClient
	edge   *Edge
}

func NewShopForwarder(client shopv1.ShopServiceClient, edge *Edge) *ShopForwarder {
	return &ShopForwarder{client: client, edge: edge}
}

func (f *ShopForwarder) CreateShop(
	ctx context.Context,
	req *connect.Request[shopv1.CreateShopRequest],
) (*connect.Response[shopv1.CreateShopResponse], error) {
	var out *shopv1.CreateShopResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CreateShop(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ShopForwarder) UpdateShop(
	ctx context.Context,
	req *connect.Request[shopv1.UpdateShopRequest],
) (*connect.Response[shopv1.UpdateShopResponse], error) {
	var out *shopv1.UpdateShopResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.UpdateShop(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ShopForwarder) CloseShop(
	ctx context.Context,
	req *connect.Request[shopv1.CloseShopRequest],
) (*connect.Response[shopv1.CloseShopResponse], error) {
	var out *shopv1.CloseShopResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CloseShop(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ShopForwarder) ReopenShop(
	ctx context.Context,
	req *connect.Request[shopv1.ReopenShopRequest],
) (*connect.Response[shopv1.ReopenShopResponse], error) {
	var out *shopv1.ReopenShopResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ReopenShop(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ShopForwarder) GetShopImageUploadUrl(
	ctx context.Context,
	req *connect.Request[shopv1.GetShopImageUploadUrlRequest],
) (*connect.Response[shopv1.GetShopImageUploadUrlResponse], error) {
	var out *shopv1.GetShopImageUploadUrlResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetShopImageUploadUrl(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ShopForwarder) GetShop(
	ctx context.Context,
	req *connect.Request[shopv1.GetShopRequest],
) (*connect.Response[shopv1.GetShopResponse], error) {
	var out *shopv1.GetShopResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetShop(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ShopForwarder) ListMyShops(
	ctx context.Context,
	req *connect.Request[shopv1.ListMyShopsRequest],
) (*connect.Response[shopv1.ListMyShopsResponse], error) {
	var out *shopv1.ListMyShopsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListMyShops(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ShopForwarder) BatchGetShops(
	ctx context.Context,
	req *connect.Request[shopv1.BatchGetShopsRequest],
) (*connect.Response[shopv1.BatchGetShopsResponse], error) {
	var out *shopv1.BatchGetShopsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.BatchGetShops(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ShopForwarder) ListShopsForStaff(
	ctx context.Context,
	req *connect.Request[shopv1.ListShopsForStaffRequest],
) (*connect.Response[shopv1.ListShopsForStaffResponse], error) {
	var out *shopv1.ListShopsForStaffResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListShopsForStaff(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *ShopForwarder) SetShopSuspension(
	ctx context.Context,
	req *connect.Request[shopv1.SetShopSuspensionRequest],
) (*connect.Response[shopv1.SetShopSuspensionResponse], error) {
	var out *shopv1.SetShopSuspensionResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.SetShopSuspension(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}
