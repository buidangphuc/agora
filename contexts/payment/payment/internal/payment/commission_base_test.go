package payment_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/payment"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
)

func TestCommissionIsChargedOnTheItemsAfterTheShopDiscount(t *testing.T) {
	cases := map[string]struct {
		rate, amount   int64
		breakdown      payment.Breakdown
		wantCredit     int64
		wantCommission int64
	}{
		"the shop discount lowers the base and shipping stays out": {
			rate: 500, amount: 310000,
			breakdown:  payment.Breakdown{ItemsSubtotal: 300000, ShippingFee: 30000, ShopDiscount: 20000},
			wantCredit: 310000, wantCommission: -14000,
		},
		"the platform discount is credited and leaves the base alone": {
			rate: 500, amount: 300000,
			breakdown:  payment.Breakdown{ItemsSubtotal: 300000, ShippingFee: 30000, ShopDiscount: 20000, PlatformDiscount: 10000},
			wantCredit: 310000, wantCommission: -14000,
		},
		"a shop discount of the whole subtotal leaves no commission": {
			rate: 500, amount: 30000,
			breakdown:  payment.Breakdown{ItemsSubtotal: 100000, ShippingFee: 30000, ShopDiscount: 100000},
			wantCredit: 30000,
		},
		"a rate of zero charges no commission": {
			amount:     310000,
			breakdown:  payment.Breakdown{ItemsSubtotal: 300000, ShippingFee: 30000, ShopDiscount: 20000},
			wantCredit: 310000,
		},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			p := fake.NewInMemoryPaymentRepository()
			l := fake.NewInMemoryLedgerRepository()
			svc := newSvc(p, nil, nil, nil, withLedger(l), withOptions(payment.WithCommissionRate(tc.rate)))
			tx, err := p.CreateTransaction(ctx, store.PaymentTransaction{OrderID: "o1", BuyerID: "b", Amount: tc.amount, Status: store.PaymentStatusPaid})
			if err != nil {
				t.Fatal(err)
			}
			if err := svc.CreditSettlementWithBreakdown(ctx, "o1", "s1", tc.amount, tc.breakdown); err != nil {
				t.Fatal(err)
			}
			entries, _, err := l.ListEntries(ctx, "s1", 0, 100)
			if err != nil {
				t.Fatal(err)
			}
			got := map[string]store.LedgerEntry{}
			for _, e := range entries {
				if e.ReferenceID != tx.ID {
					t.Fatalf("entry %+v does not reference payment %s", e, tx.ID)
				}
				got[e.Type] = e
			}
			want := 1
			if tc.wantCommission != 0 {
				want = 2
			}
			if len(entries) != want {
				t.Fatalf("%d ledger entries %+v, want %d", len(entries), entries, want)
			}
			if c := got[store.LedgerTypeOrderSettlement]; c.Amount != tc.wantCredit {
				t.Fatalf("credit %d, want %d", c.Amount, tc.wantCredit)
			}
			if tc.wantCommission != 0 {
				if c := got[store.LedgerTypeCommission]; c.Amount != tc.wantCommission || int64(c.RateBps) != tc.rate {
					t.Fatalf("commission %d at %d bps, want %d at %d bps", c.Amount, c.RateBps, tc.wantCommission, tc.rate)
				}
			}
		})
	}
}
