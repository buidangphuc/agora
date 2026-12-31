package store_test

import (
	"context"
	"errors"
	"sync"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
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
				res, err := rpcRefund(context.Background(), s, tx.ID, id, 50000)
				if err != nil || res.Refund.Amount != 30000 || res.Refund.XuAmount != 20000 {
					t.Errorf("refund %s = %+v, %v, want 30000 dong and 20000 xu", id, res.Refund, err)
				}
			})
		}
		wg.Wait()
		wantParts(t, s, tx.ID, 60000, 40000, store.PaymentStatusRefunded)
		if _, err := rpcRefund(context.Background(), s, tx.ID, "c", 1); !errors.Is(err, store.ErrNotRefundable) {
			t.Errorf("a refund of a refunded payment: %v, want ErrNotRefundable", err)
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
		if _, err := rpcRefund(context.Background(), s, tx.ID, "b", 80000); !errors.Is(err, store.ErrExceedsRemainder) {
			t.Errorf("a refund above the rest: %v, want ErrExceedsRemainder", err)
		}
		for range 2 {
			res, err := cancelRefund(context.Background(), s, tx.ID, "o")
			if err != nil || res.Refund.Amount != 0 || res.Refund.XuAmount != 70000 || res.Refund.RequestedAmount != 70000 {
				t.Errorf("cancel = %+v, %v, want 70000 xu", res.Refund, err)
			}
		}
		wantParts(t, s, tx.ID, 0, 100000, store.PaymentStatusRefunded)
	})
}

func TestARefundOfXuAloneIsAnnouncedWithoutMoney(t *testing.T) {
	postgresOnly(t, func(t *testing.T, s stores, pool *pgxpool.Pool) {
		s = announcingLedger(t, pool, s)
		mustExec(t, pool, `INSERT INTO provider_receipts (provider, provider_txn_id, attempt_id, amount, received_at, next_try_at) VALUES ('mock', 'txn', 'a', 60000, now(), now())`)
		for order, parts := range map[string][2]int64{"all-xu": {0, 100000}, "mixed": {60000, 40000}} {
			tx := paidWithXu(t, s, order, parts[0], parts[1])
			mustExec(t, pool, `UPDATE payment_transactions SET settled_provider = 'mock', settled_provider_txn_id = 'txn' WHERE id = $1`, tx.ID)
			if _, err := cancelRefund(context.Background(), s, tx.ID, order); err != nil {
				t.Fatal(err)
			}
			got := announcedRefunds(t, pool, order)
			if len(got) != 1 || got[0].GetAmount() != parts[0] || got[0].GetXuAmount() != parts[1] || got[0].GetRequestedAmount() != 100000 || got[0].GetRefundedTotal() != parts[0] {
				t.Errorf("%s: announced %v, want %d dong and %d xu", order, got, parts[0], parts[1])
			}
		}
		if n := scalar[int64](t, pool, `SELECT COALESCE(sum(amount), 0)::bigint FROM provider_refunds`); n != 60000 {
			t.Errorf("the provider is asked for %d dong, want 60000", n)
		}
		if n := scalar[int64](t, pool, `SELECT count(*) FROM provider_refunds`); n != 1 {
			t.Errorf("%d provider refunds, want 1", n)
		}
		free := paidWithXu(t, s, "free", 0, 0)
		if _, err := cancelRefund(context.Background(), s, free.ID, "free"); err != nil {
			t.Fatal(err)
		}
		if got := announcedRefunds(t, pool, "free"); len(got) != 0 {
			t.Errorf("a refund of nothing is announced: %v", got)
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
