package store_test

import (
	"context"
	"errors"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func TestOrderSettlementReportsOnlyTheMoneyBookedForThatOrder(t *testing.T) {
	eachCommissionBackend(t, func(t *testing.T, s stores, _ *pgxpool.Pool) {
		ctx := context.Background()
		first, _ := settle(t, s, "o1", "seller-1", 320000, withBreakdown(300000, 10000, 500))
		second, _ := settle(t, s, "o2", "seller-2", 100000, withBreakdown(80000, 5000, 300))
		settle(t, s, "o3", "seller-1", 70000, store.Commissionable{})
		for _, r := range []struct {
			tx, id string
			amount int64
		}{{first.ID, "r1", 64000}, {first.ID, "r2", 64000}, {second.ID, "r3", 50000}} {
			if _, err := rpcRefund(ctx, s, r.tx, r.id, r.amount); err != nil {
				t.Fatalf("refund %s: %v", r.id, err)
			}
		}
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
		settle(t, s, "credited", "seller", 1000, store.Commissionable{})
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
