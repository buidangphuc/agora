package rpc

import (
	"context"
	"slices"
	"time"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"
	"google.golang.org/protobuf/types/known/timestamppb"

	"github.com/buidangphuc/agora/contexts/ordering/order/internal/order"
	"github.com/buidangphuc/agora/contexts/ordering/order/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

type undoReader struct {
	caller             store.Caller
	seller, staff, can bool
}

func readerOf(p auth.Principal, o store.Order) undoReader {
	user := p.Type == auth.TypeUser
	can := func(permission string) bool { return user && p.HasScope(permission) }
	r := undoReader{
		caller: store.Caller{Buyer: user && isOneOf(p.ID, o.BuyerID), Seller: user && isOneOf(p.ID, o.SellerID), Can: can},
		staff:  can(staffperm.ReturnView) || can(staffperm.RefundView) || can(staffperm.DisputeView),
	}
	r.seller = r.caller.Seller || r.staff
	r.can = r.caller.Buyer || r.caller.Seller || can(staffperm.ReturnView)
	return r
}

func (r undoReader) may() bool { return r.caller.Buyer || r.caller.Seller || r.staff }

func (h *OrderHandler) ListOrderUndos(ctx context.Context, req *orderv1.ListOrderUndosRequest) (*orderv1.ListOrderUndosResponse, error) {
	principal, err := auth.RequirePrincipal(ctx)
	if err != nil {
		return nil, err
	}
	if req.GetOrderId() == "" {
		return nil, status.Error(codes.InvalidArgument, "order_id is required")
	}
	o, err := h.svc.GetOrder(ctx, req.GetOrderId())
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	if !readerOf(principal, o).may() {
		return nil, status.Error(codes.PermissionDenied, "cannot list the refunds of another user's order")
	}
	in, err := h.svc.ReadUndoInput(ctx, o.ID)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	rows, err := h.svc.UndoRows(ctx, in)
	if err != nil {
		return nil, h.fail(ctx, err)
	}
	reader := readerOf(principal, in.Order)
	res := &orderv1.ListOrderUndosResponse{OrderActions: h.svc.OrderActions(reader.caller, in)}
	for _, row := range rows {
		res.Undos = append(res.Undos, h.undoFor(reader, in.Order, row))
	}
	return res, nil
}

func stageAt(stage orderv1.UndoStage, u store.Undo) time.Time {
	switch stage {
	case orderv1.UndoStage_UNDO_STAGE_REFUND_BOOKING, orderv1.UndoStage_UNDO_STAGE_REFUND_REFUSED:
		return u.BookingAt
	case orderv1.UndoStage_UNDO_STAGE_CANCELLED_NOT_COLLECTED, orderv1.UndoStage_UNDO_STAGE_CANCELLED_ALREADY_REFUNDED:
		return u.DecidedAt
	}
	return u.MoneyStateAt
}

func (h *OrderHandler) undoFor(reader undoReader, o store.Order, row order.UndoRow) *orderv1.OrderUndo {
	w := &orderv1.OrderUndo{OrderId: o.ID, Kind: orderv1.UndoKind_UNDO_KIND_RETURN, PartsUnknown: row.PartsUnknown}
	w.OpenedAt = timestamppb.New(row.OpenedAt())
	var ret *store.OrderReturn
	if c := row.Claim; c != nil {
		ret = c
		w.ReturnId, w.Stage, w.StageAt = c.ID, store.StageOfClaim(*c), timestamppb.New(c.StatusChangedAt)
		w.AskedValue, w.ReturnReason, w.RejectReason = c.RefundAmount, c.ReasonCode, c.RejectReason
		w.ReturnKind = c.Kind
		if reader.can {
			w.ReturnNote = c.Reason
		}
		w.Channel = orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH
		if o.PaidAt != nil {
			w.Channel = orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER
		}
	}
	if e := row.Estimate; e != nil {
		w.Money, w.Xu, w.ShippingValue, w.Estimated = e.Money, e.Xu, e.Shipping, true
	}
	if u := row.Undo; u != nil {
		w.UndoId, w.Kind, w.Stage, w.Channel = u.ID, u.Kind, store.StageOfUndo(*u), u.Channel
		w.StageAt = timestamppb.New(stageAt(w.Stage, *u))
		w.Money, w.Xu, w.ShippingValue = u.MoneyBack(), u.Xu, u.Shipping
		w.AskedValue = u.Asked
		w.XuReturned = u.Xu > 0 && !u.XuOwed
		w.PaidByHand = w.Stage == orderv1.UndoStage_UNDO_STAGE_MONEY_PAID && u.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_PAID_BY_HAND
		if u.Kind == orderv1.UndoKind_UNDO_KIND_GOODWILL {
			w.AskedValue, w.ReturnKind = 0, orderv1.ReturnKind_RETURN_KIND_UNSPECIFIED
		}
		if u.Kind == orderv1.UndoKind_UNDO_KIND_CANCEL {
			w.CancelReason = orderv1.CancelReason(o.CancelReason)
		}
		if reader.seller {
			w.StockState = u.StockState
			w.BorneBy, w.PlatformVoucher, w.SellerNet = u.BorneBy, u.Voucher, u.SellerNet
		}
		if reader.staff {
			w.Actor, w.BookingState, w.Refusal, w.StaffNote = u.Actor, u.Booking, u.Refusal, u.Note
			w.GoodwillReason, w.CloseReason = u.GoodwillReason, u.CloseReason
			if u.CloseNote != "" {
				w.StaffNote = u.CloseNote
			}
		}
	}
	w.Lines = undoLines(reader, o, row)
	disputeFields(w, reader, o, ret, row.Undo)
	if deadline := h.svc.ShownDeadline(w.Stage, row, o); deadline != nil {
		w.DeadlineAt = timestamppb.New(*deadline)
	}
	w.AllowedActions = h.svc.Actions(reader.caller, row, o)
	return w
}

func disputeFields(w *orderv1.OrderUndo, reader undoReader, o store.Order, ret *store.OrderReturn, u *store.Undo) {
	if u != nil {
		w.AwardedValue = u.AwardedValue
	}
	var holds store.Holds
	switch {
	case ret != nil:
		holds = ret.Holds
	case u != nil:
		holds = u.Holds
	}
	open := holds.Open()
	if open == nil {
		return
	}
	if w.Stage == orderv1.UndoStage_UNDO_STAGE_IN_DISPUTE {
		w.StageAt = timestamppb.New(*open.ConfirmedAt)
		w.CashReported = u != nil && u.MoneyState == orderv1.UndoMoneyState_UNDO_MONEY_STATE_SELLER_SAYS_PAID
		w.OrderMoneyHeld = reader.seller && o.MoneyHeld()
	}
	if reader.staff {
		w.DisputeId, w.DisputeOpenedAt, w.DisputeUnconfirmed = open.DisputeID, timestamppb.New(open.OpenedAt), open.ConfirmedAt == nil
	}
}

func undoLines(reader undoReader, o store.Order, row order.UndoRow) []*orderv1.UndoLine {
	var out []*orderv1.UndoLine
	add := func(itemID string, quantity int32) *orderv1.UndoLine {
		line := &orderv1.UndoLine{OrderItemId: itemID, Quantity: quantity}
		if i := slices.IndexFunc(o.Items, func(item store.OrderItem) bool { return item.ID == itemID }); i >= 0 && reader.can {
			line.Title, line.VariantName = o.Items[i].Title, o.Items[i].VariantName
		}
		out = append(out, line)
		return line
	}
	if u := row.Undo; u != nil {
		for _, l := range u.Lines {
			line := add(l.ItemID, l.Quantity)
			line.GoodsValue = l.GoodsValue
			if reader.seller {
				line.RestockQuantity = l.Restock
			}
		}
		return out
	}
	for _, l := range row.Claim.Lines {
		add(l.ItemID, l.Quantity)
	}
	return out
}
