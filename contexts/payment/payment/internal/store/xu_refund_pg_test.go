package store_test

import (
	"context"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
	paymentv1 "github.com/buidangphuc/agora/packages/go/gen/platform/payment/v1"
)

func paidWithXu(t *testing.T, s stores, orderID string, money, xu int64) store.PaymentTransaction {
	t.Helper()
	tx, err := s.payments.CreateTransaction(context.Background(), store.PaymentTransaction{OrderID: orderID, BuyerID: "buyer", Amount: money, XuAmount: xu})
	if err != nil {
		t.Fatal(err)
	}
	if tx, err = s.payments.UpdateTransactionStatus(context.Background(), tx.ID, store.PaymentStatusPaid, "MOCK-REF"); err != nil {
		t.Fatal(err)
	}
	if money > 0 {
		if err := s.receive(tx); err != nil {
			t.Fatal(err)
		}
		if tx, err = s.payments.GetTransaction(context.Background(), tx.ID); err != nil {
			t.Fatal(err)
		}
	}
	return tx
}

func wantParts(t *testing.T, s stores, txID string, money, xu int64, status store.PaymentStatus) {
	t.Helper()
	tx, err := s.payments.GetTransaction(context.Background(), txID)
	if err != nil {
		t.Fatal(err)
	}
	if tx.RefundedAmount != money || tx.RefundedXu != xu || tx.Status != status {
		t.Errorf("payment has %d dong and %d xu refunded, status %d, want %d, %d and %d", tx.RefundedAmount, tx.RefundedXu, tx.Status, money, xu, status)
	}
}

func TestTwoRefundsAtOnceReturnBothParts(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		tx := paidWithXu(t, s, "o", 60000, 40000)
		var wg sync.WaitGroup
		for _, id := range []string{"a", "b"} {
			wg.Go(func() {
				if _, err := s.settle.BookUndo(context.Background(), storetest.Undo(tx, id, 50000, "seller", 0)); err != nil {
					t.Errorf("refund %s: %v", id, err)
				}
			})
		}
		wg.Wait()
		wantParts(t, s, tx.ID, 60000, 40000, store.PaymentStatusRefunded)
		if res, err := rpcRefund(context.Background(), s, tx.ID, "c", 1); err == nil || res.Answer.Code != paymentv1.UndoRefusal_UNDO_REFUSAL_ABOVE_PAYMENT {
			t.Errorf("a refund of a refunded payment: %+v %v, want a refusal", res, err)
		}
	})
}

func TestAPaymentOfXuAloneIsRefunded(t *testing.T) {
	eachBackend(t, func(t *testing.T, s stores) {
		tx := paidWithXu(t, s, "o", 0, 100000)
		if _, err := rpcRefund(context.Background(), s, tx.ID, "a", 30000); err != nil {
			t.Fatal(err)
		}
		wantParts(t, s, tx.ID, 0, 30000, store.PaymentStatusPartiallyRefunded)
		for range 2 {
			if _, err := rpcRefund(context.Background(), s, tx.ID, "cancel:o", 70000); err != nil {
				t.Fatal(err)
			}
			refunds, err := s.settle.ListRefunds(context.Background(), tx.ID)
			if err != nil || len(refunds) != 2 || refunds[1].Amount != 0 || refunds[1].XuAmount != 70000 || refunds[1].RequestedAmount != 70000 {
				t.Errorf("refunds = %+v, %v, want a cancel of 70000 xu", refunds, err)
			}
		}
		wantParts(t, s, tx.ID, 0, 100000, store.PaymentStatusRefunded)
	})
}

func TestARefundOfXuAloneAsksTheProviderForNothing(t *testing.T) {
	postgresOnly(t, func(t *testing.T, s stores, pool *pgxpool.Pool) {
		mustExec(t, pool, `INSERT INTO provider_receipts (provider, provider_txn_id, attempt_id, amount, received_at, next_try_at) VALUES ('mock', 'txn', 'a', 60000, now(), now())`)
		for order, parts := range map[string][2]int64{"all-xu": {0, 100000}, "mixed": {60000, 40000}} {
			tx := paidWithXu(t, s, order, parts[0], parts[1])
			if _, err := rpcRefund(context.Background(), s, tx.ID, "cancel:"+order, tx.Value()); err != nil {
				t.Fatal(err)
			}
		}
		if n := scalar[int64](t, pool, `SELECT COALESCE(sum(amount), 0)::bigint FROM provider_refunds`); n != 60000 {
			t.Errorf("the provider is asked for %d dong, want 60000", n)
		}
		if n := scalar[int64](t, pool, `SELECT count(*) FROM provider_refunds`); n != 1 {
			t.Errorf("%d provider refunds, want 1", n)
		}
		free := paidWithXu(t, s, "free", 0, 0)
		if _, err := rpcRefund(context.Background(), s, free.ID, "cancel:free", 0); err != nil {
			t.Fatal(err)
		}
	})
}

func TestTheStoreRefusesMoreXuBackThanWereUsed(t *testing.T) {
	pool := migratedPool(t)
	mustExec(t, pool, `INSERT INTO payment_transactions (id, order_id, buyer_id, amount, xu_amount, status) VALUES ('p1', 'o1', 'b1', 60000, 40000, 2)`)
	wantCode(t, pool, "23514", "more xu than used", `UPDATE payment_transactions SET refunded_xu = 40001`)
	wantCode(t, pool, "23514", "REFUNDED with xu left", `UPDATE payment_transactions SET status = 4, refunded_amount = 60000`)
	wantCode(t, pool, "23514", "PARTIALLY_REFUNDED without a refund", `UPDATE payment_transactions SET status = 5`)
	wantCode(t, pool, "", "PARTIALLY_REFUNDED with xu only", `UPDATE payment_transactions SET status = 5, refunded_xu = 1`)
	const insert = `INSERT INTO payment_refunds (id, payment_id, source, source_id, requested_amount, amount, xu_amount) VALUES ($1, 'p1', 'SELLER_OR_ADMIN', 'x', 100, $2, $3)`
	wantCode(t, pool, "23514", "more than asked", insert, "a", 60, 41)
	wantCode(t, pool, "23514", "negative xu", insert, "b", 60, -1)
	wantCode(t, pool, "23514", "nothing", `INSERT INTO payment_refunds (id, payment_id, source, source_id, requested_amount, amount, xu_amount) VALUES ($1, 'p1', 'ORDER_CANCEL', 'x', 100, $2, $3)`, "c", 0, 0)
	wantCode(t, pool, "", "xu alone", insert, "d", 0, 100)
	wantCode(t, pool, "23514", "an xu clawback that pays the seller", `INSERT INTO wallet_ledger (id, seller_id, type, amount, reference_id) VALUES ('e', 's', 'XU_CLAWBACK', 1, 'r')`)
	wantCode(t, pool, "23514", "an xu clawback without its refund", `INSERT INTO wallet_ledger (id, seller_id, type, amount) VALUES ('f', 's', 'XU_CLAWBACK', -1)`)
}
