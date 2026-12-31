package store_test

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
)

func TestARedeliveredCreditBooksNothingForRefundsThatWaitedForEachOther(t *testing.T) {
	postgresOnly(t, func(t *testing.T, s stores, pool *pgxpool.Pool) {
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		terms := withBreakdown(40, 2, 500)
		payment, _ := settle(t, s, "o", "seller", 10, terms)

		taped, tape := tapedLedger(t, pool)
		begun, proceed := make(chan struct{}), make(chan struct{})
		var once sync.Once
		tape.before = func(label string) {
			if label == "lock payment" {
				once.Do(func() { close(begun); <-proceed })
			}
		}
		late := make(chan error, 1)
		go func() {
			_, err := rpcRefund(ctx, stores{settle: taped}, payment.ID, "begun-first", 3)
			late <- err
		}()
		<-begun
		if _, err := rpcRefund(ctx, s, payment.ID, "applied-first", 3); err != nil {
			t.Fatal(err)
		}
		close(proceed)
		if err := <-late; err != nil {
			t.Fatal(err)
		}

		want, balance := ledgerOf(t, s, "seller")
		if _, err := s.settle.CreditSettlement(ctx, "o", "seller", terms); err != nil {
			t.Fatal(err)
		}
		got, after := ledgerOf(t, s, "seller")
		for _, typ := range []string{store.LedgerTypeCommissionReversal, store.LedgerTypePlatformVoucherClawback} {
			if len(want[typ]) != 1 || len(got[typ]) != 1 {
				t.Errorf("%s: %d entries before the redelivery and %d after it, want 1", typ, len(want[typ]), len(got[typ]))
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

func TestARedeliveredCreditBooksNothingWhenAnotherRefundCarriesTheDong(t *testing.T) {
	postgresOnly(t, func(t *testing.T, s stores, pool *pgxpool.Pool) {
		ctx := context.Background()
		terms := withBreakdown(10, 1, 1000)
		payment, _ := settle(t, s, "o", "seller", 10, terms)
		if _, err := rpcRefund(ctx, s, payment.ID, "r1", 6); err != nil {
			t.Fatal(err)
		}
		for _, e := range []store.LedgerEntry{
			store.ReversalEntry("seller", "rpc:r1", 1),
			store.ClawbackEntry("seller", "rpc:r1", 1),
		} {
			if _, err := pool.Exec(ctx, `INSERT INTO wallet_ledger (id, seller_id, type, amount, status, reference_id)
				VALUES (gen_random_uuid()::text, $1, $2, $3, $4, $5)`, e.SellerID, e.Type, e.Amount, e.Status, e.ReferenceID); err != nil {
				t.Fatal(err)
			}
		}
		if _, err := rpcRefund(ctx, s, payment.ID, "r2", 4); err != nil {
			t.Fatal(err)
		}

		_, balance := ledgerOf(t, s, "seller")
		if _, err := s.settle.CreditSettlement(ctx, "o", "seller", terms); err != nil {
			t.Fatal(err)
		}
		got, after := ledgerOf(t, s, "seller")
		if sum := sumOf(got[store.LedgerTypeCommissionReversal]); sum != 1 {
			t.Errorf("reversals total %d, want 1", sum)
		}
		if sum := sumOf(got[store.LedgerTypePlatformVoucherClawback]); sum != -1 {
			t.Errorf("clawbacks total %d, want -1", sum)
		}
		if after != balance {
			t.Errorf("the redelivery moved the balance from %d to %d", balance, after)
		}
	})
}
