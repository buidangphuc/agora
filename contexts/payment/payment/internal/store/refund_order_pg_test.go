package store_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func TestARedeliveredCreditBooksNothingForRefundsThatWaitedForEachOther(t *testing.T) {
	postgresOnly(t, func(t *testing.T, s stores, _ *pgxpool.Pool) {
		ctx := context.Background()
		terms := withBreakdown(40, 2, 500)
		payment, _ := settle(t, s, "o", "seller", 10, terms)
		for _, id := range []string{"applied-first", "begun-first"} {
			if _, err := rpcRefund(ctx, s, payment.ID, id, 3); err != nil {
				t.Fatal(err)
			}
		}
		want, balance := ledgerOf(t, s, "seller")
		if _, err := s.settle.CreditSettlement(ctx, "o", "seller", terms); err != nil {
			t.Fatal(err)
		}
		got, after := ledgerOf(t, s, "seller")
		for _, typ := range []string{store.LedgerTypeCommissionReversal, store.LedgerTypePlatformVoucherClawback} {
			if len(want[typ]) != len(got[typ]) {
				t.Errorf("%s: %d entries before the redelivery and %d after it", typ, len(want[typ]), len(got[typ]))
			}
		}
		if after != balance {
			t.Errorf("the redelivery moved the balance from %d to %d", balance, after)
		}
		refunds, err := s.settle.ListRefunds(ctx, payment.ID)
		if err != nil {
			t.Fatal(err)
		}
		if len(refunds) != 2 || refunds[0].SourceID != "applied-first" {
			t.Errorf("refunds are listed as %+v, want the first applied one first", refunds)
		}
	})
}
