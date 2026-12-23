package store_test

import (
	"context"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
)

const insertLedgerSQL = `INSERT INTO wallet_ledger (id, seller_id, type, amount, status, reference_id)
	VALUES ($1, $2, $3, $4, $5, $6)`

func tryInsert(pool *pgxpool.Pool, id, typ string, amount int64, status string, ref any) error {
	_, err := pool.Exec(context.Background(), insertLedgerSQL, id, "seller-fee", typ, amount, status, ref)
	return err
}

// seller-fee-charge req5: The store refuses a positive fee row; refuses a fee row without a
// reference; refuses a second fee row for one reference.
func TestSubscriptionFeeConstraints(t *testing.T) {
	pool := migratedPool(t)

	t.Run("accepts a negative referenced fee row", func(t *testing.T) {
		if err := tryInsert(pool, "fee-ok", "SUBSCRIPTION_FEE", -500, "COMPLETED", "sub-ok"); err != nil {
			t.Fatalf("valid fee row refused: %v", err)
		}
	})

	t.Run("refuses a positive fee row", func(t *testing.T) {
		if err := tryInsert(pool, "fee-pos", "SUBSCRIPTION_FEE", 500, "COMPLETED", "sub-pos"); err == nil {
			t.Fatal("positive fee row accepted")
		}
	})

	t.Run("refuses a zero fee row", func(t *testing.T) {
		if err := tryInsert(pool, "fee-zero", "SUBSCRIPTION_FEE", 0, "COMPLETED", "sub-zero"); err == nil {
			t.Fatal("zero fee row accepted")
		}
	})

	t.Run("refuses a fee row without a reference", func(t *testing.T) {
		if err := tryInsert(pool, "fee-noref", "SUBSCRIPTION_FEE", -500, "COMPLETED", nil); err == nil {
			t.Fatal("fee row without reference accepted")
		}
	})

	t.Run("refuses a second fee row for one reference", func(t *testing.T) {
		if err := tryInsert(pool, "fee-dup", "SUBSCRIPTION_FEE", -500, "COMPLETED", "sub-ok"); err == nil {
			t.Fatal("second fee row for the same reference accepted")
		}
		if n := scalar[int](t, pool, `SELECT count(*) FROM wallet_ledger WHERE type='SUBSCRIPTION_FEE' AND reference_id='sub-ok'`); n != 1 {
			t.Fatalf("fee rows for reference = %d, want 1", n)
		}
	})

	t.Run("ad spend stays refused", func(t *testing.T) {
		if err := tryInsert(pool, "ad-1", "AD_SPEND", -100, "COMPLETED", "ad-ref"); err == nil {
			t.Fatal("AD_SPEND row accepted")
		}
	})
}
