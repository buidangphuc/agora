package store_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store"
	"github.com/buidangphuc/agora/contexts/payment/payment/internal/store/storetest"
)

func TestErasingABuyerEmptiesTheNotesOfTheirRefunds(t *testing.T) {
	pool := migratedPool(t)
	mustExec(t, pool, `INSERT INTO payment_attempts (id, buyer_id, method, amount, status, provider, expires_at, created_at, updated_at)
		VALUES ('a-b', 'B', 1, 1, 'SETTLED', 'mock', now(), now(), now()), ('a-c', 'C', 1, 1, 'SETTLED', 'mock', now(), now(), now())`)
	mustExec(t, pool, `INSERT INTO payment_transactions (id, order_id, buyer_id, amount) VALUES ('t-b', 'o-1', 'B', 100)`)
	mustExec(t, pool, `INSERT INTO provider_receipts (provider, provider_txn_id, attempt_id, amount, received_at, next_try_at) VALUES
		('mock', 'by-attempt', 'a-b', 1, now(), now()), ('mock', 'by-payment', 'unknown', 1, now(), now()), ('mock', 'other', 'a-c', 1, now(), now())`)
	mustExec(t, pool, `INSERT INTO unmatched_money (id, provider, provider_txn_id, transaction_id, amount, reason)
		VALUES ('u', 'mock', 'by-payment', 't-b', 1, 'UNKNOWN_ATTEMPT')`)
	mustExec(t, pool, `INSERT INTO provider_refunds (id, provider, provider_txn_id, unmatched_id, amount, next_try_at, paid_by_hand, bank_reference, by_hand_reason, note, resolved_by) VALUES
		('r-attempt', 'mock', 'by-attempt', NULL, 1, now(), true, 'FT1', 'other', 'called B', 'fp'),
		('r-payment', 'mock', 'by-payment', 'u', 1, now(), true, 'FT2', 'account_closed', 'B closed it', 'fp'),
		('r-other', 'mock', 'other', NULL, 1, now(), true, 'FT3', 'other', 'called C', 'fp')`)

	wallets := store.NewPostgresWalletRepository(pool, storetest.Money(pool))
	for range 2 {
		if err := wallets.EraseAccount(context.Background(), "B"); err != nil {
			t.Fatal(err)
		}
	}
	var kept int
	if err := pool.QueryRow(context.Background(), `SELECT count(*) FROM provider_refunds WHERE id IN ('r-attempt', 'r-payment')
		AND note = '' AND by_hand_reason <> '' AND bank_reference <> '' AND resolved_by = 'fp'`).Scan(&kept); err != nil || kept != 2 {
		t.Errorf("%d of 2 notes emptied with code, reference and actor kept, %v", kept, err)
	}
	var note string
	if err := pool.QueryRow(context.Background(), `SELECT note FROM provider_refunds WHERE id = 'r-other'`).Scan(&note); err != nil || note != "called C" {
		t.Errorf("the note about another buyer = %q, %v", note, err)
	}
	wantCode(t, pool, "23514", "other without a note, not erased", `UPDATE provider_refunds SET note = $1 WHERE id = 'r-other'`, "")
}
