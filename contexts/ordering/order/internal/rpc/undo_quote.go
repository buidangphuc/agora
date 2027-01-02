package rpc

import (
	"context"
	"errors"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func (h *OrderHandler) QuoteUndo(ctx context.Context, req *orderv1.QuoteUndoRequest) (*orderv1.QuoteUndoResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetOrderId() == "" {
		return nil, status.Error(codes.InvalidArgument, "order_id is required")
	}
	goodwill := store.Goodwill{Goods: req.GetGoodwill().GetGoodsAmount(), Shipping: req.GetGoodwill().GetShippingAmount()}
	switch req.GetAsk().(type) {
	case nil:
		return nil, status.Error(codes.InvalidArgument, "what to quote is required")
	case *orderv1.QuoteUndoRequest_ReturnId:
		if req.GetReturnId() == "" {
			return nil, status.Error(codes.InvalidArgument, "return id is required")
		}
	}
	if req.GetNewReturn().GetAmount() < 0 || goodwill.Goods < 0 || goodwill.Shipping < 0 {
		return nil, status.Error(codes.InvalidArgument, "the amounts must not be negative")
	}
	o, err := h.svc.GetOrder(ctx, req.GetOrderId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	if !mayQuote(principal, req, o) {
		return nil, status.Error(codes.PermissionDenied, "cannot quote a refund of this order")
	}
	in, err := h.svc.ReadUndoInput(ctx, o.ID)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	var q order.Quote
	switch req.GetAsk().(type) {
	case *orderv1.QuoteUndoRequest_NewReturn:
		ask := req.GetNewReturn()
		q, err = h.svc.QuoteNewReturn(in, store.ClaimAsk{
			Kind: ask.GetKind(), Reason: ask.GetReasonCode(), Lines: claimLines(ask.GetLines()), Amount: ask.GetAmount(),
		})
	case *orderv1.QuoteUndoRequest_ReturnId:
		q, err = h.svc.QuoteReturn(in, req.GetReturnId())
	case *orderv1.QuoteUndoRequest_Goodwill:
		q, err = h.svc.QuoteGoodwill(in, goodwill)
	case *orderv1.QuoteUndoRequest_Cancel:
		q, err = h.svc.QuoteCancel(in)
	}
	if errors.Is(err, store.ErrInvalidClaim) && !overClaimLimit(err) {
		return nil, status.Error(codes.InvalidArgument, err.Error())
	}
	if err != nil {
		return nil, h.fail(ctx, err, statusRefusal("order cannot be cancelled in its current status"))
	}
	res := &orderv1.QuoteUndoResponse{
		AskedValue: q.Asked, GoodsValue: q.Undo.Goods, ShippingValue: q.Undo.Shipping, Xu: q.Undo.Xu, Channel: q.Undo.Channel,
		GoodsLeft: q.GoodsLeft, ShippingLeft: q.ShippingLeft,
	}
	if q.Undo.Channel != orderv1.UndoChannel_UNDO_CHANNEL_NONE {
		res.Money = q.Undo.Money
	}
	if principal.ID != o.BuyerID {
		res.PlatformVoucher = q.Undo.Voucher
	}
	for _, line := range q.Lines {
		res.Lines = append(res.Lines, &orderv1.QuoteLine{
			OrderItemId: line.ItemID, Quantity: line.Quantity, QuantityLeft: line.Left, GoodsValue: line.GoodsValue,
		})
	}
	res.ClaimLimit, res.GoodsBlocked = q.ClaimLimit, q.GoodsBlocked
	return res, nil
}

func mayQuote(p auth.Principal, req *orderv1.QuoteUndoRequest, o store.Order) bool {
	if p.Type != auth.TypeUser {
		return false
	}
	switch req.GetAsk().(type) {
	case *orderv1.QuoteUndoRequest_ReturnId:
		return accessTo(p, staffperm.ReturnDecide, o.SellerID) != refused
	case *orderv1.QuoteUndoRequest_Goodwill:
		return accessTo(p, staffperm.PaymentRefund, o.SellerID) != refused
	}
	return isOneOf(p.ID, o.BuyerID)
}
