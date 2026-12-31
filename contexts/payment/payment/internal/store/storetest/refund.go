// Package storetest books refunds for the tests of payment the way a goodwill refund of order does.
package storetest

import (
	"context"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"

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
	var platform int64
	if view, err := svc.GetOrderSettlement(ctx, tx.OrderID); err == nil {
		platform = view.Credited - tx.Value()
	}
	err = svc.BookUndo(ctx, payment.Undo{
		ID: "rpc:" + id, OrderID: tx.OrderID, Kind: orderv1.UndoKind_UNDO_KIND_GOODWILL, Channel: orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER,
		Value: amount, Money: amount, AskedValue: amount, Sums: *Sums(tx.Value(), tx.RefundedValue()+amount, platform),
	})
	if err != nil {
		return store.PaymentTransaction{}, err
	}
	return svc.FindTransaction(ctx, paymentID)
}

// Returned books the refund of a return through the service, as the event of order does.
func Returned(ctx context.Context, svc *payment.Service, orderID, returnID string, amount int64) error {
	var value, refunded int64
	if tx, err := svc.FindTransaction(ctx, orderID); err == nil {
		value, refunded = tx.Value(), tx.RefundedValue()
	}
	return svc.BookUndo(ctx, payment.Undo{
		ID: "return:" + returnID, OrderID: orderID, ReturnID: returnID, Kind: orderv1.UndoKind_UNDO_KIND_RETURN,
		Channel: orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER, Value: amount, Money: amount, AskedValue: amount,
		Sums: *Sums(value, refunded+amount, 0),
	})
}
