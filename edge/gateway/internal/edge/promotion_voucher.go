package edge

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	promotionv1 "github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/promotion/v1/promotionv1connect"
)

// ── VoucherService ──

type VoucherForwarder struct {
	promotionv1connect.UnimplementedVoucherServiceHandler
	client promotionv1.VoucherServiceClient
	edge   *Edge
}

func NewVoucherForwarder(client promotionv1.VoucherServiceClient, edge *Edge) *VoucherForwarder {
	return &VoucherForwarder{client: client, edge: edge}
}

func (f *VoucherForwarder) CreateVoucher(
	ctx context.Context,
	req *connect.Request[promotionv1.CreateVoucherRequest],
) (*connect.Response[promotionv1.CreateVoucherResponse], error) {
	var out *promotionv1.CreateVoucherResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CreateVoucher(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *VoucherForwarder) GetVoucher(
	ctx context.Context,
	req *connect.Request[promotionv1.GetVoucherRequest],
) (*connect.Response[promotionv1.GetVoucherResponse], error) {
	var out *promotionv1.GetVoucherResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetVoucher(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *VoucherForwarder) ListVouchers(
	ctx context.Context,
	req *connect.Request[promotionv1.ListVouchersRequest],
) (*connect.Response[promotionv1.ListVouchersResponse], error) {
	var out *promotionv1.ListVouchersResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListVouchers(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *VoucherForwarder) ListMyVouchers(
	ctx context.Context,
	req *connect.Request[promotionv1.ListMyVouchersRequest],
) (*connect.Response[promotionv1.ListMyVouchersResponse], error) {
	p, ok := principalFrom(ctx)
	if !ok || p.ptype == "anonymous" || p.id == "" || p.id == "anonymous" {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("authentication required"))
	}
	var out *promotionv1.ListMyVouchersResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListMyVouchers(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *VoucherForwarder) ValidateAndReserve(
	ctx context.Context,
	req *connect.Request[promotionv1.ValidateAndReserveRequest],
) (*connect.Response[promotionv1.ValidateAndReserveResponse], error) {
	var out *promotionv1.ValidateAndReserveResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ValidateAndReserve(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *VoucherForwarder) DeactivateVoucher(
	ctx context.Context,
	req *connect.Request[promotionv1.DeactivateVoucherRequest],
) (*connect.Response[promotionv1.DeactivateVoucherResponse], error) {
	var out *promotionv1.DeactivateVoucherResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.DeactivateVoucher(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *VoucherForwarder) UpdateVoucher(
	ctx context.Context,
	req *connect.Request[promotionv1.UpdateVoucherRequest],
) (*connect.Response[promotionv1.UpdateVoucherResponse], error) {
	var out *promotionv1.UpdateVoucherResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.UpdateVoucher(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *VoucherForwarder) ListMyShopVouchers(
	ctx context.Context,
	req *connect.Request[promotionv1.ListMyShopVouchersRequest],
) (*connect.Response[promotionv1.ListMyShopVouchersResponse], error) {
	if err := requireAuthenticated(ctx); err != nil {
		return nil, err
	}
	var out *promotionv1.ListMyShopVouchersResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListMyShopVouchers(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *VoucherForwarder) DeactivateMyShopVoucher(
	ctx context.Context,
	req *connect.Request[promotionv1.DeactivateMyShopVoucherRequest],
) (*connect.Response[promotionv1.DeactivateMyShopVoucherResponse], error) {
	if err := requireAuthenticated(ctx); err != nil {
		return nil, err
	}
	var out *promotionv1.DeactivateMyShopVoucherResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.DeactivateMyShopVoucher(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *VoucherForwarder) DeleteVoucher(
	ctx context.Context,
	req *connect.Request[promotionv1.DeleteVoucherRequest],
) (*connect.Response[promotionv1.DeleteVoucherResponse], error) {
	var out *promotionv1.DeleteVoucherResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.DeleteVoucher(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *VoucherForwarder) SaveVoucher(
	ctx context.Context,
	req *connect.Request[promotionv1.SaveVoucherRequest],
) (*connect.Response[promotionv1.SaveVoucherResponse], error) {
	if err := requireAuthenticated(ctx); err != nil {
		return nil, err
	}
	var out *promotionv1.SaveVoucherResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.SaveVoucher(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *VoucherForwarder) UnsaveVoucher(
	ctx context.Context,
	req *connect.Request[promotionv1.UnsaveVoucherRequest],
) (*connect.Response[promotionv1.UnsaveVoucherResponse], error) {
	if err := requireAuthenticated(ctx); err != nil {
		return nil, err
	}
	var out *promotionv1.UnsaveVoucherResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.UnsaveVoucher(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, promotionErr(err)
	}
	return connect.NewResponse(out), nil
}
