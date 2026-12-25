package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func TestXuIncomeCountsTheWindowLessRefunds(t *testing.T) {
	postgresOnly(t, func(t *testing.T, s stores, pool *pgxpool.Pool) {
		ctx := context.Background()
		credit := func(seller, order string, money, xu int64) store.PaymentTransaction {
			t.Helper()
			tx := paidWithXu(t, s, order, money, xu)
			if _, err := s.settle.CreditSettlement(ctx, order, seller, withBreakdown(money+xu, 0, 500)); err != nil {
				t.Fatal(err)
			}
			return tx
		}
		sell := func(seller, order string, cash, xu, voucher int64) {
			t.Helper()
			if err := s.settle.CreditCodShare(ctx, store.CodSale{OrderID: order, SellerID: seller, Cash: cash, Xu: xu, Voucher: voucher}); err != nil {
				t.Fatal(err)
			}
		}
		credit("online", "o1", 60000, 40000)
		credit("online", "o2", 100000, 0)
		refunded := credit("online", "o3", 50000, 50000)
		if _, err := rpcRefund(ctx, s, refunded.ID, "r1", 50000); err != nil {
			t.Fatal(err)
		}
		credit("online", "old", 0, 900000)
		mustExec(t, pool, `UPDATE wallet_ledger SET created_at = now() - interval '31 days' WHERE reference_id = (SELECT id FROM payment_transactions WHERE order_id = 'old')`)

		sell("cash", "c1", 60000, 40000, 10000)
		sell("cash", "c2", 100000, 0, 0)
		if err := s.settle.ReverseCodShare(ctx, store.CodShareReversal{ReturnID: "ret", OrderID: "c1", SellerID: "cash", Xu: 10000, Voucher: 2500}); err != nil {
			t.Fatal(err)
		}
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
		if entries, _ := ledgerOf(t, s, "cash"); len(entries[store.LedgerTypeCodPlatformShare]) != 2 {
			t.Errorf("the cash seller has %d shares, want 2: a sale for cash alone earns none", len(entries[store.LedgerTypeCodPlatformShare]))
		}
	})
}
