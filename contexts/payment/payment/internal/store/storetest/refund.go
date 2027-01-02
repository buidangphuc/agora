// Package storetest books undos for the tests of payment the way order decides them.
package storetest

import (
	"context"
	"strings"
	"sync"

	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/undocalc"
)

type Payments interface {
	GetTransaction(ctx context.Context, id string) (store.PaymentTransaction, error)
}

// Undo takes goods worth amount of a payment whose whole value is goods, borne by the seller. The prefix of id gives the
// kind: "return:", "cancel:" or else a goodwill refund.
func Undo(tx store.PaymentTransaction, id string, amount int64, seller string, platform int64) store.UndoAsked {
	value, before := tx.Value(), tx.RefundedValue()
	xu := undocalc.Share(tx.XuAmount, before+amount, value) - undocalc.Share(tx.XuAmount, before, value)
	voucher := undocalc.Share(platform, before+amount, value) - undocalc.Share(platform, before, value)
	u := store.Undo{Undo: books.Undo{
		ID: id, OrderID: tx.OrderID, SellerID: seller, Kind: orderv1.UndoKind_UNDO_KIND_GOODWILL,
		Channel: orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER, BorneBy: orderv1.UndoBearer_UNDO_BEARER_SELLER, Before: before,
		OrderValue: value, Goods: amount, Money: amount - xu, Xu: xu, Voucher: voucher, VoucherGoods: voucher, GoodsPaid: value,
		GoodsUndone: before + amount, AllGoodsUndone: before+amount >= value,
	}, Asked: amount}
	switch {
	case strings.HasPrefix(id, "return:"):
		u.Kind, u.ReturnID = orderv1.UndoKind_UNDO_KIND_RETURN, strings.TrimPrefix(id, "return:")
	case strings.HasPrefix(id, "cancel:"):
		u.Kind = orderv1.UndoKind_UNDO_KIND_CANCEL
	default:
		u.ID = "rpc:" + strings.TrimPrefix(id, "rpc:")
	}
	return store.UndoAsked{Undo: u}
}

// Asked is the undo of amount of the payment as it stands now. The seller and the platform share come from the credit, so
// an undo asked before the credit takes no share and names "seller".
func Asked(ctx context.Context, payments Payments, ledger store.SettlementLedger, paymentID, id string, amount int64) (store.UndoAsked, error) {
	tx, err := payments.GetTransaction(ctx, paymentID)
	if err != nil {
		return store.UndoAsked{}, err
	}
	seller, platform := "seller", int64(0)
	if st, err := ledger.OrderStatement(ctx, tx.OrderID, store.StatementReader{Staff: true}); err == nil {
		seller, platform = creditOf(st, tx, seller)
	}
	return Undo(tx, id, amount, seller, platform), nil
}

type asking struct {
	ledger        store.SettlementLedger
	paymentID, id string
}

var sent sync.Map

// Goodwill books a goodwill refund of amount. The same id again sends the same undo again, as order does.
func Goodwill(ctx context.Context, payments Payments, ledger store.SettlementLedger, paymentID, id string, amount int64) (store.UndoAnswer, error) {
	key := asking{ledger: ledger, paymentID: paymentID, id: id}
	stored, ok := sent.Load(key)
	if !ok {
		in, err := Asked(ctx, payments, ledger, paymentID, id, amount)
		if err != nil {
			return store.UndoAnswer{}, err
		}
		stored, _ = sent.LoadOrStore(key, in)
	}
	return ledger.BookUndo(ctx, stored.(store.UndoAsked))
}

// Cancel books the cancel that takes all that is left of the payment.
func Cancel(ctx context.Context, payments Payments, ledger store.SettlementLedger, paymentID string) (store.UndoAnswer, error) {
	tx, err := payments.GetTransaction(ctx, paymentID)
	if err != nil {
		return store.UndoAnswer{}, err
	}
	return Goodwill(ctx, payments, ledger, paymentID, "cancel:"+tx.OrderID, tx.Value()-tx.RefundedValue())
}

// Decided books a goodwill refund through the service, as the event of order does.
func Decided(ctx context.Context, svc *payment.Service, paymentID, id string, amount int64) (store.PaymentTransaction, error) {
	tx, err := svc.FindTransaction(ctx, paymentID)
	if err != nil {
		return store.PaymentTransaction{}, err
	}
	if err := svc.BookUndo(ctx, asked(ctx, svc, tx, "rpc:"+id, amount)); err != nil {
		return store.PaymentTransaction{}, err
	}
	return svc.FindTransaction(ctx, paymentID)
}

// Returned books the refund of a return through the service, as the event of order does. The same return again sends the
// same undo again.
func Returned(ctx context.Context, svc *payment.Service, orderID, returnID string, amount int64) error {
	_, err := book(ctx, svc, orderID, "return:"+returnID, func(store.PaymentTransaction) int64 { return amount })
	return err
}

// Cancelled books the cancel that takes all that is left of the payment of the order.
func Cancelled(ctx context.Context, svc *payment.Service, orderID string) error {
	_, err := book(ctx, svc, orderID, "cancel:"+orderID, func(tx store.PaymentTransaction) int64 {
		return tx.Value() - tx.RefundedValue()
	})
	return err
}

type deciding struct {
	svc *payment.Service
	id  string
}

var decided sync.Map

func book(ctx context.Context, svc *payment.Service, orderID, id string, amount func(store.PaymentTransaction) int64) (store.UndoAsked, error) {
	key := deciding{svc: svc, id: id}
	stored, ok := decided.Load(key)
	if !ok {
		tx, err := svc.FindTransaction(ctx, orderID)
		if err != nil {
			tx = store.PaymentTransaction{OrderID: orderID}
		}
		stored, _ = decided.LoadOrStore(key, asked(ctx, svc, tx, id, amount(tx)))
	}
	in := stored.(store.UndoAsked)
	return in, svc.BookUndo(ctx, in)
}

func asked(ctx context.Context, svc *payment.Service, tx store.PaymentTransaction, id string, amount int64) store.UndoAsked {
	seller, platform := "s1", int64(0)
	if st, err := svc.GetOrderStatement(ctx, tx.OrderID, store.StatementReader{Staff: true}); err == nil {
		seller, platform = creditOf(st, tx, seller)
	}
	return Undo(tx, id, amount, seller, platform)
}

func creditOf(st store.OrderStatement, tx store.PaymentTransaction, otherwise string) (string, int64) {
	for _, total := range st.Totals {
		if total.Type == paymentv1.WalletTransactionType_WALLET_TRANSACTION_TYPE_ORDER_SETTLEMENT {
			return st.SellerID, total.Amount - tx.Value()
		}
	}
	return otherwise, 0
}

// Unpaid is the cancel of an order that order takes for unpaid.
func Unpaid(tx store.PaymentTransaction) store.UndoAsked {
	in := Undo(tx, "cancel:"+tx.OrderID, tx.Value(), "s1", 0)
	in.Undo.Channel, in.Undo.Before, in.Undo.GoodsUndone, in.Undo.AllGoodsUndone = orderv1.UndoChannel_UNDO_CHANNEL_NONE, 0, tx.Value(), true
	return in
}
