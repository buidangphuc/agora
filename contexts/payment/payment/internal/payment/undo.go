package payment

import (
	"context"
	"strings"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

// Undo is one decision of order that takes back a sale, whole or in part.
type Undo struct {
	ID, OrderID, SellerID, ReturnID string
	Kind                            orderv1.UndoKind
	Channel                         orderv1.UndoChannel
	Value, Money, Xu, Voucher       int64
	AskedValue                      int64
	Sums                            store.UndoSums
}

// BookUndo books an undo under its id, which is the refund key of the older event of the same
// decision, so whichever of the two comes second changes nothing.
func (s *Service) BookUndo(ctx context.Context, u Undo) error {
	if u.Channel == orderv1.UndoChannel_UNDO_CHANNEL_NONE {
		return s.VoidCancelledOrder(ctx, u.OrderID)
	}
	if u.Channel == orderv1.UndoChannel_UNDO_CHANNEL_SELLER_CASH {
		if u.Xu+u.Voucher == 0 {
			return nil
		}
		return s.ReverseCodShare(ctx, store.CodShareReversal{
			ReturnID: u.ReturnID, OrderID: u.OrderID, SellerID: u.SellerID, Xu: u.Xu, Voucher: u.Voucher,
		})
	}
	if s.settle == nil {
		return ErrSettlementNotConfigured
	}
	tx, err := s.settle.SettledTransaction(ctx, u.OrderID)
	if err != nil {
		return err
	}
	req := store.RefundRequest{PaymentID: tx.ID, Key: u.ID, Undo: &u.Sums}
	switch u.Kind {
	case orderv1.UndoKind_UNDO_KIND_CANCEL:
		req.Source, req.SourceID, req.Reason, req.Mode = store.RefundSourceOrderCancel, u.OrderID, "order_cancelled", store.RefundRemainder
	case orderv1.UndoKind_UNDO_KIND_GOODWILL:
		req.Source, req.SourceID, req.Reason, req.Mode = store.RefundSourceSellerOrAdmin, strings.TrimPrefix(u.ID, "rpc:"), "goodwill", store.RefundClamp
		req.Requested, req.Value = u.AskedValue, u.Value
	default:
		req.Source, req.SourceID, req.Reason, req.Mode = store.RefundSourceReturn, u.ReturnID, "return_refunded", store.RefundClamp
		req.Requested, req.Value = u.AskedValue, u.Value
	}
	res, err := s.applyRefund(ctx, req)
	if err != nil {
		return err
	}
	if res.Created && (res.Refund.Amount != u.Money || res.Refund.XuAmount != u.Xu) {
		s.logger.WarnContext(ctx, "refund differs from the undo", "order_id", u.OrderID, "undo_id", u.ID,
			"money", res.Refund.Amount, "xu", res.Refund.XuAmount, "undo_money", u.Money, "undo_xu", u.Xu)
	}
	return nil
}
