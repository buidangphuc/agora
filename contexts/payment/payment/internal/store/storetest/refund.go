// Package storetest books refunds for the tests of payment the way a goodwill refund of order does.
package storetest

import (
	"context"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/undocalc"
)

type Payments interface {
	GetTransaction(ctx context.Context, id string) (store.PaymentTransaction, error)
}

// Sums are the sums of an undo that takes goods worth of the payment, with the platform voucher in step.
func Sums(value, undone, platform int64) *store.UndoSums {
	undone = min(undone, value)
	return &store.UndoSums{
		GoodsPaid: value, GoodsUndone: undone, VoucherUndone: undocalc.Share(platform, undone, value), AllGoods: undone == value,
	}
}

func Request(id string, amount int64) store.RefundRequest {
	return store.RefundRequest{
		Key: "rpc:" + id, Source: store.RefundSourceSellerOrAdmin, SourceID: id,
		Requested: amount, Value: amount, Reason: "goodwill", Mode: store.RefundClamp,
	}
}

// Goodwill books a goodwill refund of amount. The platform share is read from the credit, so a refund booked before the
// credit takes none of it.
func Goodwill(ctx context.Context, payments Payments, ledger store.SettlementLedger, paymentID, id string, amount int64) (store.RefundResult, error) {
	req := Request(id, amount)
	req.PaymentID = paymentID
	if amount > 0 {
		tx, err := payments.GetTransaction(ctx, paymentID)
		if err != nil {
			return store.RefundResult{}, err
		}
		var platform int64
		if view, err := ledger.OrderSettlement(ctx, tx.OrderID); err == nil {
			platform = view.Credited - tx.Value()
		}
		req.Undo = Sums(tx.Value(), tx.RefundedValue()+amount, platform)
	}
	return ledger.ApplyRefund(ctx, req)
}

// Decided books the same refund through the service, as the event of order does.
func Decided(ctx context.Context, svc *payment.Service, paymentID, id string, amount int64) (store.PaymentTransaction, error) {
	tx, err := svc.FindTransaction(ctx, paymentID)
	if err != nil {
		return store.PaymentTransaction{}, err
	}
	u := part(ctx, svc, tx, amount)
	u.ID, u.Kind = "rpc:"+id, orderv1.UndoKind_UNDO_KIND_GOODWILL
	if err := svc.BookUndo(ctx, store.UndoAsked{Undo: store.Undo{Undo: u, Asked: amount}}); err != nil {
		return store.PaymentTransaction{}, err
	}
	return svc.FindTransaction(ctx, paymentID)
}

// Returned books the refund of a return through the service, as the event of order does.
func Returned(ctx context.Context, svc *payment.Service, orderID, returnID string, amount int64) error {
	tx, err := svc.FindTransaction(ctx, orderID)
	if err != nil {
		tx = store.PaymentTransaction{OrderID: orderID}
	}
	u := part(ctx, svc, tx, amount)
	u.ID, u.Kind = "return:"+returnID, orderv1.UndoKind_UNDO_KIND_RETURN
	return svc.BookUndo(ctx, store.UndoAsked{Undo: store.Undo{Undo: u, ReturnID: returnID, Asked: amount}})
}

// part is an undo of goods worth amount of a payment whose whole value is goods, borne by the seller.
func part(ctx context.Context, svc *payment.Service, tx store.PaymentTransaction, amount int64) books.Undo {
	value, before := tx.Value(), tx.RefundedValue()
	seller, platform := "s1", int64(0)
	if view, err := svc.GetOrderSettlement(ctx, tx.OrderID); err == nil {
		seller, platform = view.SellerID, view.Credited-value
	}
	xu := undocalc.Share(tx.XuAmount, before+amount, value) - undocalc.Share(tx.XuAmount, before, value)
	voucher := undocalc.Share(platform, before+amount, value) - undocalc.Share(platform, before, value)
	return books.Undo{
		OrderID: tx.OrderID, SellerID: seller, Channel: orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER,
		BorneBy: orderv1.UndoBearer_UNDO_BEARER_SELLER, Before: before, OrderValue: value, Goods: amount, Money: amount - xu, Xu: xu,
		Voucher: voucher, VoucherGoods: voucher, GoodsPaid: value, GoodsUndone: before + amount, AllGoodsUndone: before+amount >= value,
	}
}
