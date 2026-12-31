package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
)

func legacyErasedReferrer(t *testing.T, releaseIn time.Duration) (store.ReferralRepository, func(string) string) {
	t.Helper()
	pool := schemaPool(t)
	r := store.NewPostgresReferralRepo(pool)
	if _, err := r.CreateCode(context.Background(), "alice", "REFAAAA1111"); err != nil {
		t.Fatal(err)
	}
	signup(t, r, "bob", "REFAAAA1111", t0)
	complete(t, r, "bob", "o1", t0.Add(releaseIn), t0, 50)
	execAll(t, pool, `DELETE FROM referral_codes WHERE user_id = 'alice'`)
	return r, func(q string) string { return snapshot(t, pool, q) }
}

func TestVoidedRewardOfErasedReferrerIsNotReselected(t *testing.T) {
	ctx := context.Background()
	r, snap := legacyErasedReferrer(t, time.Hour)
	now := t0.Add(2 * time.Hour)

	n, err := r.ReleaseDue(ctx, releaseIn(now, 5, 50))
	if err != nil || n != 0 {
		t.Fatalf("first sweep = %d, %v; want 0 releases and no error", n, err)
	}
	if got := snap(`SELECT status FROM referral_rewards WHERE order_id = 'o1'`); got != "VOID" {
		t.Fatalf("reward = %s, want VOID", got)
	}
	if got := snap(`SELECT event_type FROM referral_outbox_events WHERE event_type = '` + typeReleased + `'`); got != "" {
		t.Fatalf("release outbox rows = %q, want none", got)
	}
	n, err = r.ReleaseDue(ctx, releaseIn(now.Add(time.Minute), 5, 50))
	if err != nil || n != 0 {
		t.Fatalf("second sweep = %d, %v; want 0 releases and no error", n, err)
	}
	if got := snap(`SELECT status FROM referral_rewards WHERE order_id = 'o1'`); got != "VOID" {
		t.Fatalf("reward after second sweep = %s, want VOID", got)
	}
}

func TestSweepVoidsNotDueRewardOfErasedReferrer(t *testing.T) {
	ctx := context.Background()
	r, snap := legacyErasedReferrer(t, 48*time.Hour)

	n, err := r.ReleaseDue(ctx, releaseIn(t0.Add(time.Hour), 5, 50))
	if err != nil || n != 0 {
		t.Fatalf("sweep = %d, %v; want 0 releases and no error", n, err)
	}
	if got := snap(`SELECT status FROM referral_rewards WHERE order_id = 'o1'`); got != "VOID" {
		t.Fatalf("not-due reward of an erased referrer = %s, want VOID", got)
	}
}

func TestPostgresOrderCompletedForErasedReferrerIsNoOp(t *testing.T) {
	ctx := context.Background()
	pool := schemaPool(t)
	r := store.NewPostgresReferralRepo(pool)
	if _, err := r.CreateCode(ctx, "alice", "REFAAAA1111"); err != nil {
		t.Fatal(err)
	}
	signup(t, r, "bob", "REFAAAA1111", t0)
	if err := r.EraseUser(ctx, "alice"); err != nil {
		t.Fatal(err)
	}

	complete(t, r, "bob", "o1", t0.Add(time.Hour), t0, 50)

	if n := count(t, pool, `SELECT count(*) FROM referral_rewards`); n != 0 {
		t.Fatalf("rewards = %d, want 0", n)
	}
	if ref, _ := r.GetReferral(ctx, "bob"); ref.Status != store.StatusAttributed {
		t.Fatalf("referral = %s, want ATTRIBUTED", ref.Status)
	}
	if n := count(t, pool, `SELECT count(*) FROM referral_buyer_orders WHERE buyer_id = 'bob'`); n != 1 {
		t.Fatalf("buyer order rows = %d, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM referral_processed_events WHERE event_id = 'oc-o1'`); n != 1 {
		t.Fatalf("processed event rows = %d, want 1", n)
	}
}

func TestPostgresClosingForAnErasedReferrerIsNoOp(t *testing.T) {
	ctx := context.Background()
	r, snap := legacyErasedReferrer(t, time.Hour)
	before := snap(`SELECT row_to_json(w)::text FROM referral_rewards w`)

	err := r.ApplyReturnsClosed(ctx, store.ReturnsClosedInput{EventID: "rc-1", OrderID: "o1", ClosedAt: t0, AllGoodsUndone: true, At: t0.Add(time.Minute)})
	if err != nil {
		t.Fatalf("ApplyReturnsClosed = %v, want success", err)
	}
	if got := snap(`SELECT row_to_json(w)::text FROM referral_rewards w`); got != before {
		t.Fatalf("reward changed:\nbefore %s\nafter  %s", before, got)
	}
}
