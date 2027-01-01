package edge

import (
	"context"
	"errors"

	"connectrpc.com/connect"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/gen/platform/order/v1/orderv1connect"
)

type OrderForwarder struct {
	orderv1connect.UnimplementedOrderServiceHandler
	client orderv1.OrderServiceClient
	edge   *Edge
}

func NewOrderForwarder(client orderv1.OrderServiceClient, edge *Edge) *OrderForwarder {
	return &OrderForwarder{client: client, edge: edge}
}

func (f *OrderForwarder) CreateOrder(
	ctx context.Context,
	req *connect.Request[orderv1.CreateOrderRequest],
) (*connect.Response[orderv1.CreateOrderResponse], error) {
	octx, err := f.edge.outgoingWithIdempotencyKey(ctx, req.Header())
	if err != nil {
		return nil, err
	}
	var out *orderv1.CreateOrderResponse
	err = f.edge.callWrite(octx, func(c context.Context) error {
		var e error
		out, e = f.client.CreateOrder(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) GetOrder(
	ctx context.Context,
	req *connect.Request[orderv1.GetOrderRequest],
) (*connect.Response[orderv1.GetOrderResponse], error) {
	var out *orderv1.GetOrderResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetOrder(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) CalculateShippingFee(
	ctx context.Context,
	req *connect.Request[orderv1.CalculateShippingFeeRequest],
) (*connect.Response[orderv1.CalculateShippingFeeResponse], error) {
	var out *orderv1.CalculateShippingFeeResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CalculateShippingFee(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) ListBuyerOrders(
	ctx context.Context,
	req *connect.Request[orderv1.ListBuyerOrdersRequest],
) (*connect.Response[orderv1.ListBuyerOrdersResponse], error) {
	var out *orderv1.ListBuyerOrdersResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListBuyerOrders(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) ListSellerOrders(
	ctx context.Context,
	req *connect.Request[orderv1.ListSellerOrdersRequest],
) (*connect.Response[orderv1.ListSellerOrdersResponse], error) {
	var out *orderv1.ListSellerOrdersResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListSellerOrders(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) UpdateOrderStatus(
	ctx context.Context,
	req *connect.Request[orderv1.UpdateOrderStatusRequest],
) (*connect.Response[orderv1.UpdateOrderStatusResponse], error) {
	var out *orderv1.UpdateOrderStatusResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.UpdateOrderStatus(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) CancelOrder(
	ctx context.Context,
	req *connect.Request[orderv1.CancelOrderRequest],
) (*connect.Response[orderv1.CancelOrderResponse], error) {
	var out *orderv1.CancelOrderResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CancelOrder(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) GetSagaState(
	ctx context.Context,
	req *connect.Request[orderv1.GetSagaStateRequest],
) (*connect.Response[orderv1.GetSagaStateResponse], error) {
	var out *orderv1.GetSagaStateResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetSagaState(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) ForceFailSaga(
	ctx context.Context,
	req *connect.Request[orderv1.ForceFailSagaRequest],
) (*connect.Response[orderv1.ForceFailSagaResponse], error) {
	var out *orderv1.ForceFailSagaResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ForceFailSaga(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) ListSellerCodFlags(
	ctx context.Context,
	req *connect.Request[orderv1.ListSellerCodFlagsRequest],
) (*connect.Response[orderv1.ListSellerCodFlagsResponse], error) {
	var out *orderv1.ListSellerCodFlagsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListSellerCodFlags(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) ResolveSellerCodFlag(
	ctx context.Context,
	req *connect.Request[orderv1.ResolveSellerCodFlagRequest],
) (*connect.Response[orderv1.ResolveSellerCodFlagResponse], error) {
	var out *orderv1.ResolveSellerCodFlagResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ResolveSellerCodFlag(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) ListOrdersForStaff(
	ctx context.Context,
	req *connect.Request[orderv1.ListOrdersForStaffRequest],
) (*connect.Response[orderv1.ListOrdersForStaffResponse], error) {
	var out *orderv1.ListOrdersForStaffResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListOrdersForStaff(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) ListReturnsForStaff(
	ctx context.Context,
	req *connect.Request[orderv1.ListReturnsForStaffRequest],
) (*connect.Response[orderv1.ListReturnsForStaffResponse], error) {
	var out *orderv1.ListReturnsForStaffResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListReturnsForStaff(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

// ── RMA Returns ──

func (f *OrderForwarder) CreateReturnRequest(
	ctx context.Context,
	req *connect.Request[orderv1.CreateReturnRequestRequest],
) (*connect.Response[orderv1.CreateReturnRequestResponse], error) {
	var out *orderv1.CreateReturnRequestResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CreateReturnRequest(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) GetReturnRequest(
	ctx context.Context,
	req *connect.Request[orderv1.GetReturnRequestRequest],
) (*connect.Response[orderv1.GetReturnRequestResponse], error) {
	var out *orderv1.GetReturnRequestResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetReturnRequest(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) ListOrderReturns(
	ctx context.Context,
	req *connect.Request[orderv1.ListOrderReturnsRequest],
) (*connect.Response[orderv1.ListOrderReturnsResponse], error) {
	var out *orderv1.ListOrderReturnsResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListOrderReturns(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) DecideReturn(
	ctx context.Context,
	req *connect.Request[orderv1.DecideReturnRequest],
) (*connect.Response[orderv1.DecideReturnResponse], error) {
	var out *orderv1.DecideReturnResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.DecideReturn(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) ReportCashPaid(
	ctx context.Context,
	req *connect.Request[orderv1.ReportCashPaidRequest],
) (*connect.Response[orderv1.ReportCashPaidResponse], error) {
	var out *orderv1.ReportCashPaidResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ReportCashPaid(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) ConfirmCashReceived(
	ctx context.Context,
	req *connect.Request[orderv1.ConfirmCashReceivedRequest],
) (*connect.Response[orderv1.ConfirmCashReceivedResponse], error) {
	var out *orderv1.ConfirmCashReceivedResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ConfirmCashReceived(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) CloseCashClaim(
	ctx context.Context,
	req *connect.Request[orderv1.CloseCashClaimRequest],
) (*connect.Response[orderv1.CloseCashClaimResponse], error) {
	var out *orderv1.CloseCashClaimResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CloseCashClaim(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) CreateGoodwillRefund(
	ctx context.Context,
	req *connect.Request[orderv1.CreateGoodwillRefundRequest],
) (*connect.Response[orderv1.CreateGoodwillRefundResponse], error) {
	var out *orderv1.CreateGoodwillRefundResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CreateGoodwillRefund(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) RetryUndoBooking(
	ctx context.Context,
	req *connect.Request[orderv1.RetryUndoBookingRequest],
) (*connect.Response[orderv1.RetryUndoBookingResponse], error) {
	var out *orderv1.RetryUndoBookingResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.RetryUndoBooking(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

// ── Shipments & Fulfillment Tracking ──

func (f *OrderForwarder) CreateShipment(
	ctx context.Context,
	req *connect.Request[orderv1.CreateShipmentRequest],
) (*connect.Response[orderv1.CreateShipmentResponse], error) {
	var out *orderv1.CreateShipmentResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.CreateShipment(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) GetShipmentTracking(
	ctx context.Context,
	req *connect.Request[orderv1.GetShipmentTrackingRequest],
) (*connect.Response[orderv1.GetShipmentTrackingResponse], error) {
	var out *orderv1.GetShipmentTrackingResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.GetShipmentTracking(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) ConfirmReceipt(
	ctx context.Context,
	req *connect.Request[orderv1.ConfirmReceiptRequest],
) (*connect.Response[orderv1.ConfirmReceiptResponse], error) {
	if p, ok := principalFrom(ctx); !ok || p.unidentified() {
		return nil, connect.NewError(connect.CodeUnauthenticated, errors.New("authentication required"))
	}
	var out *orderv1.ConfirmReceiptResponse
	err := f.edge.callWrite(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ConfirmReceipt(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) PreviewCheckout(
	ctx context.Context,
	req *connect.Request[orderv1.PreviewCheckoutRequest],
) (*connect.Response[orderv1.PreviewCheckoutResponse], error) {
	var out *orderv1.PreviewCheckoutResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.PreviewCheckout(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) ListOrderUndos(
	ctx context.Context,
	req *connect.Request[orderv1.ListOrderUndosRequest],
) (*connect.Response[orderv1.ListOrderUndosResponse], error) {
	var out *orderv1.ListOrderUndosResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListOrderUndos(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) QuoteUndo(
	ctx context.Context,
	req *connect.Request[orderv1.QuoteUndoRequest],
) (*connect.Response[orderv1.QuoteUndoResponse], error) {
	var out *orderv1.QuoteUndoResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.QuoteUndo(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}

func (f *OrderForwarder) ListUndoWork(
	ctx context.Context,
	req *connect.Request[orderv1.ListUndoWorkRequest],
) (*connect.Response[orderv1.ListUndoWorkResponse], error) {
	var out *orderv1.ListUndoWorkResponse
	err := f.edge.callRead(f.edge.outgoing(ctx, req.Header()), func(c context.Context) error {
		var e error
		out, e = f.client.ListUndoWork(c, req.Msg)
		return e
	})
	if err != nil {
		return nil, toConnectErr(err)
	}
	return connect.NewResponse(out), nil
}
