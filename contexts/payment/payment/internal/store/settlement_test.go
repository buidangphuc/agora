package store_test

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/books"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/fake"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

// stores is one backend under test: the settlement ledger plus the stores it writes.
type stores struct {
	settle   store.SettlementLedger
	ledger   store.LedgerRepository
	payments store.PaymentRepository
	wallets  store.WalletRepository
	book     func(books.Batch) error
	receive  func(store.PaymentTransaction) error
}

func inMemoryStores(*testing.T) stores {
	p := fake.NewInMemoryPaymentRepository()
	l := fake.NewInMemoryLedgerRepository()
	return stores{
		settle: fake.NewInMemorySettlementLedger(p, l), ledger: l, payments: p, wallets: fake.NewInMemoryWalletRepository(l),
		book: func(b books.Batch) error { _, err := l.Book(b); return err },
		receive: func(tx store.PaymentTransaction) error {
			p.LinkReceipt(tx.ID, "mock", "txn-"+tx.ID, tx.Amount)
			return nil
		},
	}
}

func postgresStores(t *testing.T) stores {
	pool := migratedPool(t)
	return stores{
		settle:   storetest.PostgresLedger(pool),
		ledger:   store.NewPostgresLedgerRepository(pool),
		payments: store.NewPostgresPaymentRepository(pool),
		wallets:  store.NewPostgresWalletRepository(pool),
		book:     func(b books.Batch) error { return storetest.Write(context.Background(), pool, b) },
		receive: func(tx store.PaymentTransaction) error {
			return storetest.Receipt(context.Background(), pool, tx)
		},
	}
}

// eachBackend runs fn against the in-memory stores and and the testkit Postgres.
func eachBackend(t *testing.T, fn func(t *testing.T, s stores)) {
	t.Run("memory", func(t *testing.T) { fn(t, inMemoryStores(t)) })
	t.Run("postgres", func(t *testing.T) { fn(t, postgresStores(t)) })
}

func paidTx(t *testing.T, s stores, orderID string, amount int64) store.PaymentTransaction {
	t.Helper()
	ctx := context.Background()
	tx, err := s.payments.CreateTransaction(ctx, store.PaymentTransaction{OrderID: orderID, BuyerID: "buyer", Amount: amount})
	if err != nil {
		t.Fatalf("create tx: %v", err)
	}
	tx, err = s.payments.UpdateTransactionStatus(ctx, tx.ID, store.PaymentStatusPaid, "MOCK-REF")
	if err != nil {
		t.Fatalf("pay tx: %v", err)
	}
	if amount > 0 {
		if err := s.receive(tx); err != nil {
			t.Fatalf("receipt: %v", err)
		}
		if tx, err = s.payments.GetTransaction(ctx, tx.ID); err != nil {
			t.Fatalf("get tx: %v", err)
		}
	}
	return tx
}

// countByType counts the seller's entries of typ referencing ref, and sums the balance.
func ledgerOf(t *testing.T, s stores, seller string) (map[string][]store.LedgerEntry, int64) {
	t.Helper()
	ctx := context.Background()
	entries, _, err := s.ledger.ListEntries(ctx, seller, 0, 1000)
	if err != nil {
		t.Fatalf("list: %v", err)
	}
	out := map[string][]store.LedgerEntry{}
	for _, e := range entries {
		out[e.Type] = append(out[e.Type], e)
	}
	bal, err := s.ledger.Balance(ctx, seller)
	if err != nil {
		t.Fatalf("balance: %v", err)
	}
	return out, bal
}

func wantOne(t *testing.T, got []store.LedgerEntry, amount int64, ref string) {
	t.Helper()
	if len(got) != 1 || got[0].Amount != amount || got[0].ReferenceID != ref {
		t.Fatalf("want exactly one entry of %d ref %s, got %+v", amount, ref, got)
	}
}

type refunded struct {
	Transaction store.PaymentTransaction
	Answer      store.UndoAnswer
}

func rpcRefund(ctx context.Context, s stores, txID, id string, amount int64) (refunded, error) {
	answer, err := storetest.Goodwill(ctx, s.payments, s.settle, txID, id, amount)
	if err != nil {
		return refunded{}, err
	}
	if answer.State != paymentv1.UndoBookingState_UNDO_BOOKING_STATE_BOOKED {
		return refunded{Answer: answer}, fmt.Errorf("undo %s refused: %v", id, answer.Code)
	}
	tx, err := s.payments.GetTransaction(ctx, txID)
	return refunded{Transaction: tx, Answer: answer}, err
}

// wantRefunds asserts the payment's refunded amount, status and number of refund rows.
func wantRefunds(t *testing.T, s stores, txID string, refunded int64, st store.PaymentStatus, n int) []store.Refund {
	t.Helper()
	ctx := context.Background()
	tx, err := s.payments.GetTransaction(ctx, txID)
	if err != nil {
		t.Fatalf("get tx: %v", err)
	}
	refunds, err := s.settle.ListRefunds(ctx, txID)
	if err != nil {
		t.Fatalf("list refunds: %v", err)
	}
	if tx.RefundedAmount != refunded || tx.Status != st || len(refunds) != n {
		t.Fatalf("payment refunded=%d status=%d refunds=%d, want %d/%d/%d (%+v)", tx.RefundedAmount, tx.Status, len(refunds), refunded, st, n, refunds)
	}
	var sum int64
	for _, r := range refunds {
		sum += r.Amount
	}
	if sum != refunded {
		t.Fatalf("sum of applied refunds %d != refunded_amount %d", sum, refunded)
	}
	return refunds
}

func TestCreditSettlement_DuplicateIsNoop(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		tx := paidTx(t, s, "o-dup", 500000)
		r1, err := s.settle.CreditSettlement(ctx, "o-dup", "seller", store.Commissionable{})
		if err != nil || !r1.Credited {
			t.Fatalf("first credit: %+v %v", r1, err)
		}
		r2, err := s.settle.CreditSettlement(ctx, "o-dup", "seller", store.Commissionable{})
		if err != nil || r2.Credited {
			t.Fatalf("second credit must be a no-op: %+v %v", r2, err)
		}
		got, bal := ledgerOf(t, s, "seller")
		wantOne(t, got[store.LedgerTypeOrderSettlement], 500000, tx.OrderID)
		if got[store.LedgerTypeOrderSettlement][0].Status != store.LedgerStatusCompleted || bal != 500000 {
			t.Fatalf("balance %d, entries %+v", bal, got)
		}
	})
}

func TestCreditSettlement_NoSettledTransaction(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		if _, err := s.settle.CreditSettlement(ctx, "o-none", "seller", store.Commissionable{}); !errors.Is(err, store.ErrNotSettled) {
			t.Fatalf("no tx: want ErrNotSettled, got %v", err)
		}
		if _, err := s.payments.CreateTransaction(ctx, store.PaymentTransaction{OrderID: "o-pending", BuyerID: "b", Amount: 10}); err != nil {
			t.Fatal(err)
		}
		if _, err := s.settle.CreditSettlement(ctx, "o-pending", "seller", store.Commissionable{}); !errors.Is(err, store.ErrNotSettled) {
			t.Fatalf("pending tx: want ErrNotSettled, got %v", err)
		}
		if got, bal := ledgerOf(t, s, "seller"); len(got) != 0 || bal != 0 {
			t.Fatalf("nothing may be written: %+v %d", got, bal)
		}
	})
}

func TestCreditThenRefund_OneCreditOneDeduction(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		tx := paidTx(t, s, "o-cr", 500000)
		if _, err := s.settle.CreditSettlement(ctx, "o-cr", "seller", store.Commissionable{}); err != nil {
			t.Fatal(err)
		}
		res, err := rpcRefund(ctx, s, tx.ID, "r1", 200000)
		if err != nil || res.Answer.SellerNet != -200000 || res.Transaction.Status != store.PaymentStatusPartiallyRefunded || res.Transaction.RefundedAmount != 200000 {
			t.Fatalf("refund: %+v %v", res, err)
		}
		// Redelivered credit after the refund writes nothing more.
		if r, err := s.settle.CreditSettlement(ctx, "o-cr", "seller", store.Commissionable{}); err != nil || r.Credited || r.Deducted {
			t.Fatalf("redelivered credit: %+v %v", r, err)
		}
		got, bal := ledgerOf(t, s, "seller")
		wantOne(t, got[store.LedgerTypeOrderSettlement], 500000, tx.OrderID)
		wantOne(t, got[store.LedgerTypeRefundDeduction], -200000, "rpc:r1")
		if bal != 300000 {
			t.Fatalf("balance %d, want 300000", bal)
		}
		if res, err := rpcRefund(ctx, s, tx.ID, "r2", 300001); err == nil || res.Answer.Code != paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_PAYMENT {
			t.Fatalf("refund above the remainder: want a refusal, got %+v %v", res, err)
		}
	})
}

func TestRefundThenCredit_OneCreditOneDeduction(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		tx := paidTx(t, s, "o-rc", 500000)
		res, err := rpcRefund(ctx, s, tx.ID, "r1", 500000)
		if err != nil || res.Answer.SellerNet != 0 {
			t.Fatalf("refund before credit must not deduct: %+v %v", res, err)
		}
		if got, bal := ledgerOf(t, s, "seller"); len(got) != 0 || bal != 0 {
			t.Fatalf("refund without credit wrote %+v (%d)", got, bal)
		}
		r, err := s.settle.CreditSettlement(ctx, "o-rc", "seller", store.Commissionable{})
		if err != nil || !r.Credited || !r.Deducted {
			t.Fatalf("credit after refund: %+v %v", r, err)
		}
		if r, err := s.settle.CreditSettlement(ctx, "o-rc", "seller", store.Commissionable{}); err != nil || r.Credited || r.Deducted {
			t.Fatalf("redelivered credit: %+v %v", r, err)
		}
		got, bal := ledgerOf(t, s, "seller")
		wantOne(t, got[store.LedgerTypeOrderSettlement], 500000, tx.OrderID)
		wantOne(t, got[store.LedgerTypeRefundDeduction], -500000, "rpc:r1")
		if bal != 0 {
			t.Fatalf("balance %d, want 0", bal)
		}
	})
}

func TestRefundWithoutCredit_WritesNoDeduction(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		tx := paidTx(t, s, "o-nc", 500000)
		if _, err := rpcRefund(ctx, s, tx.ID, "r1", 500000); err != nil {
			t.Fatal(err)
		}
		if got, bal := ledgerOf(t, s, "seller"); len(got) != 0 || bal != 0 {
			t.Fatalf("got %+v (%d), want an empty ledger", got, bal)
		}
		if _, err := rpcRefund(ctx, s, "no-such-tx", "r2", 1); !errors.Is(err, store.ErrTransactionNotFound) {
			t.Fatalf("unknown tx: want ErrTransactionNotFound, got %v", err)
		}
	})
}

// Eight concurrent calls with the same key write one refund and one deduction.
func TestConcurrentRefunds_SameKeyWritesOnce(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		tx := paidTx(t, s, "o-race", 500000)
		if _, err := s.settle.CreditSettlement(ctx, "o-race", "seller", store.Commissionable{}); err != nil {
			t.Fatal(err)
		}
		var wg sync.WaitGroup
		for i := 0; i < 8; i++ {
			wg.Add(1)
			go func() {
				defer wg.Done()
				res, err := rpcRefund(ctx, s, tx.ID, "same", 100000)
				if err != nil {
					t.Errorf("unexpected error: %v", err)
					return
				}
				if res.Answer.Version != 1 {
					t.Errorf("version %d, want 1", res.Answer.Version)
				}
				if res.Transaction.RefundedAmount != 100000 {
					t.Errorf("refunded %d, want 100000", res.Transaction.RefundedAmount)
				}
			}()
		}
		wg.Wait()
		wantRefunds(t, s, tx.ID, 100000, store.PaymentStatusPartiallyRefunded, 1)
		got, bal := ledgerOf(t, s, "seller")
		wantOne(t, got[store.LedgerTypeRefundDeduction], -100000, "rpc:same")
		if bal != 400000 {
			t.Fatalf("balance %d, want 400000", bal)
		}
	})
}

// Credit and refund racing each other end with one credit and one deduction whichever
// wins the payment row.
func TestConcurrentCreditAndRefund(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		ctx := context.Background()
		for i := 0; i < 10; i++ {
			order := "o-cr-race-" + string(rune('a'+i))
			tx := paidTx(t, s, order, 1000)
			var wg sync.WaitGroup
			wg.Add(2)
			go func() {
				defer wg.Done()
				if _, err := s.settle.CreditSettlement(ctx, order, "seller-cr", store.Commissionable{}); err != nil {
					t.Errorf("credit: %v", err)
				}
			}()
			go func() {
				defer wg.Done()
				if _, err := s.settle.BookUndo(ctx, storetest.Undo(tx, "r-"+order, 1000, "seller-cr", 0)); err != nil {
					t.Errorf("refund: %v", err)
				}
			}()
			wg.Wait()
		}
		got, bal := ledgerOf(t, s, "seller-cr")
		if len(got[store.LedgerTypeOrderSettlement]) != 10 || len(got[store.LedgerTypeRefundDeduction]) != 10 || bal != 0 {
			t.Fatalf("credits=%d deductions=%d balance=%d, want 10/10/0",
				len(got[store.LedgerTypeOrderSettlement]), len(got[store.LedgerTypeRefundDeduction]), bal)
		}
	})
}

// The store itself refuses the invalid rows of the seller-settlement-credit store
// scenarios, through the repository's own insert path.
func TestLedgerStoreRejectsInvalidRows_Postgres(t *testing.T) {
	pool := migratedPool(t)
	insert := func(id, typ string, amount int64, reference any) error {
		_, err := pool.Exec(context.Background(), `INSERT INTO wallet_ledger (id, seller_id, type, amount, status, reference_id)
			VALUES ($1, 'seller', $2, $3, $4, $5)`, id, typ, amount, store.LedgerStatusCompleted, reference)
		return err
	}
	if err := insert("first", store.LedgerTypeOrderSettlement, 500, "tx"); err != nil {
		t.Fatal(err)
	}
	for name, c := range map[string]struct {
		err  error
		code string
	}{
		"second settlement for one payment":  {insert("a", store.LedgerTypeOrderSettlement, 500, "tx"), "23505"},
		"settlement that is not positive":    {insert("b", store.LedgerTypeOrderSettlement, -1, "fresh-ref"), "23514"},
		"refund deduction without reference": {insert("c", store.LedgerTypeRefundDeduction, -1, nil), "23514"},
	} {
		if pgCode(c.err) != c.code {
			t.Errorf("%s: want SQLSTATE %s, got %v", name, c.code, c.err)
		}
	}
	if bal := scalar[int64](t, pool, `SELECT COALESCE(SUM(amount), 0)::BIGINT FROM wallet_ledger WHERE seller_id = 'seller'`); bal != 500 {
		t.Fatalf("balance %d, want 500 (unchanged)", bal)
	}
}
