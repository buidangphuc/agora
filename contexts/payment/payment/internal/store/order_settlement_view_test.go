package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	orderv1 "github.com/buidangphuc/agora/packages/go/gen/platform/order/v1"
)

func TestOrderSettlementReportsOnlyTheMoneyBookedForThatOrder(t *testing.T) {
	eachCommissionBackend(t, func(t *testing.T, s stores, _ *pgxpool.Pool) {
		ctx := context.Background()
		sale := func(order, seller string, money, voucher, commission int64, rate int32) {
			t.Helper()
			b, ok := books.Sale{OrderID: order, SellerID: seller, Money: money, Voucher: voucher, Commission: commission, RateBps: rate}.Batch()
			if !ok {
				t.Fatal("nothing to write")
			}
			book(t, s, b)
		}
		undo := func(id, order, seller string, goods, undone, paid, voucher, commission int64) {
			t.Helper()
			book(t, s, batchOf(t)(books.Undo{
				ID: "rpc:" + id, OrderID: order, SellerID: seller, Channel: orderv1.UndoChannel_UNDO_CHANNEL_PROVIDER,
				Goods: goods, Money: goods, Voucher: voucher, GoodsPaid: paid, GoodsUndone: undone,
			}.Batch(commission)))
		}
		sale("o1", "seller-1", 320000, 10000, 15000, 500)
		sale("o2", "seller-2", 100000, 5000, 2400, 300)
		sale("o3", "seller-1", 70000, 0, 0, 0)
		undo("r1", "o1", "seller-1", 64000, 64000, 320000, 2000, 15000)
		undo("r2", "o1", "seller-1", 64000, 128000, 320000, 2000, 15000)
		undo("r3", "o2", "seller-2", 50000, 50000, 100000, 2500, 2400)
		for order, want := range map[string]store.OrderSettlementView{
			"o1": {
				SellerID: "seller-1", Credited: 330000, Commission: 15000, CommissionRateBps: 500,
				CommissionReversed: 6000, RefundDeducted: 128000, PlatformVoucherClawback: 4000,
			},
			"o2": {
				SellerID: "seller-2", Credited: 105000, Commission: 2400, CommissionRateBps: 300,
				CommissionReversed: 1200, RefundDeducted: 50000, PlatformVoucherClawback: 2500,
			},
			"o3": {SellerID: "seller-1", Credited: 70000},
		} {
			got, err := s.settle.OrderSettlement(ctx, order)
			if err != nil {
				t.Fatalf("%s: %v", order, err)
			}
			if got != want {
				t.Errorf("%s reads %+v, want %+v", order, got, want)
			}
		}
	})
}

func TestOrderSettlementWithoutACreditIsNotSettled(t *testing.T) {
	eachCommissionBackend(t, func(t *testing.T, s stores, _ *pgxpool.Pool) {
		ctx := context.Background()
		saleOf(t, s, "seller", "credited", 1000)
		paidTx(t, s, "paid", 1000)
		voided, err := s.payments.CreateTransaction(ctx, store.PaymentTransaction{OrderID: "voided", BuyerID: "buyer", Amount: 1000})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := s.payments.UpdateStatus(ctx, voided.ID, store.PaymentStatusCancelled, ""); err != nil {
			t.Fatal(err)
		}
		for _, order := range []string{"paid", "voided", "unknown"} {
			if v, err := s.settle.OrderSettlement(ctx, order); !errors.Is(err, store.ErrNotSettled) {
				t.Errorf("%s: want ErrNotSettled, got %+v, %v", order, v, err)
			}
		}
	})
}
