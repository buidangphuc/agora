package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
)

func TestXuIncomeCountsTheWindowLessRefunds(t *testing.T) {
	postgresOnly(t, func(t *testing.T, s stores, pool *pgxpool.Pool) {
		s.book = func(b books.Batch) error { return storetest.Write(context.Background(), pool, b) }
		ctx := context.Background()
		credit := func(seller, order string, money, xu int64) store.PaymentTransaction {
			t.Helper()
			tx := paidWithXu(t, s, order, money, xu)
			if _, err := s.settle.CreditSettlement(ctx, order, seller, withBreakdown(money+xu, 0, 500)); err != nil {
				t.Fatal(err)
			}
			book(t, s, batchOf(t)(books.Sale{OrderID: order, SellerID: seller, Money: money, Xu: xu}.Batch()))
			return tx
		}
		sell := func(seller, order string, cash, xu, voucher int64) {
			t.Helper()
			if err := s.settle.CreditCodShare(ctx, store.CodSale{OrderID: order, SellerID: seller, Cash: cash, Xu: xu, Voucher: voucher}); err != nil {
				t.Fatal(err)
			}
			if b, ok := (books.Sale{OrderID: order, SellerID: seller, Xu: xu, Voucher: voucher, Cash: true}).Batch(); ok {
				book(t, s, b)
			}
		}
		credit("online", "o1", 60000, 40000)
		credit("online", "o2", 100000, 0)
		refunded := credit("online", "o3", 50000, 50000)
		if _, err := rpcRefund(ctx, s, refunded.ID, "r1", 50000); err != nil {
			t.Fatal(err)
		}
		credit("online", "old", 0, 900000)
		mustExec(t, pool, `UPDATE ledger_batches SET created_at = now() - interval '31 days' WHERE order_id = 'old'`)

		sell("cash", "c1", 60000, 40000, 10000)
		sell("cash", "c2", 100000, 0, 0)
		mustExec(t, pool, `INSERT INTO payment_undos (undo_id, order_id, seller_id, seq, kind, channel, borne_by, before_value, asked_value,
			goods_value, shipping_value, money, xu, platform_voucher, platform_voucher_goods, order_value, goods_paid, goods_undone,
			all_goods_undone, state, decided_at)
			VALUES ('rpc:ret', 'c1', 'cash', 1, $1, $2, $3, 0, 20000, 20000, 0, 10000, 10000, 2500, 2500, 100000, 100000, 20000, FALSE, $4, now())`,
			"return", store.UndoChannelSellerCash, "seller", store.UndoBooked)
		sell("cash", "c-old", 0, 900000, 0)
		mustExec(t, pool, `UPDATE cod_sales SET created_at = now() - interval '31 days' WHERE order_id = 'c-old'`)

		got, err := s.ledger.XuIncome(ctx, []string{"online", "cash", "nobody"}, time.Now().Add(-30*24*time.Hour))
		if err != nil {
			t.Fatal(err)
		}
		for seller, want := range map[string]store.XuIncome{
			"online": {Xu: 65000, Sales: 250000},
			"cash":   {Xu: 30000, Sales: 190000},
			"nobody": {},
		} {
			if got[seller] != want {
				t.Errorf("%s has %+v, want %+v", seller, got[seller], want)
			}
		}
	})
}
