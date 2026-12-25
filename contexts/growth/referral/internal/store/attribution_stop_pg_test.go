package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestAStopDuringARegistrationLeavesOneAttributionAfterTheRedelivery_Postgres(t *testing.T) {
	const waiting = `SELECT count(*) FROM pg_stat_activity
		WHERE wait_event_type = 'Lock' AND datname = current_database() AND query LIKE '%referral_codes WHERE code%'`
	in := store.UserRegisteredInput{EventID: "ev-1", UserID: "bob", ReferralCode: "REFAAAA1111", RegisteredAt: t0, At: t0, LifetimeCap: 50}

	for name, crash := range map[string]bool{"the context ends": false, "the connection dies": true} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			pool := schemaPool(t)
			r := store.NewPostgresReferralRepo(pool)
			mustCode(t, r, "alice", in.ReferralCode)
			owner, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = owner.Rollback(ctx) }()
			if _, err := owner.Exec(ctx, `SELECT 1 FROM referral_codes WHERE user_id = 'alice' FOR UPDATE`); err != nil {
				t.Fatal(err)
			}

			running, stop := context.WithCancel(ctx)
			defer stop()
			stopped := make(chan error, 1)
			go func() { stopped <- r.ApplyUserRegistered(running, in) }()
			testkit.Eventually(t, 20*time.Second, func() bool { return count(t, pool, waiting) == 1 })
			if crash {
				count(t, pool, `SELECT count(pg_terminate_backend(pid)) FROM pg_stat_activity
					WHERE wait_event_type = 'Lock' AND datname = current_database() AND query LIKE '%referral_codes WHERE code%'`)
			} else {
				stop()
			}
			if err := <-stopped; err == nil {
				t.Fatal("the interrupted registration reported success, so its offset would be committed")
			}
			if err := owner.Rollback(ctx); err != nil {
				t.Fatal(err)
			}
			if n := count(t, pool, `SELECT (SELECT count(*) FROM referrals) + (SELECT count(*) FROM referral_outbox_events)`); n != 0 {
				t.Fatalf("referrals and events after the stop = %d, want 0", n)
			}

			for _, delivery := range []string{"redelivery after the stop", "redelivery after a stop between the commit and the offset"} {
				if err := r.ApplyUserRegistered(ctx, in); err != nil {
					t.Fatalf("%s: %v", delivery, err)
				}
				if n := count(t, pool, `SELECT count(*) FROM referral_outbox_events WHERE event_type = $1 AND aggregate_id = 'bob'`, typeAttributed); n != 1 {
					t.Fatalf("%s: ReferralAttributed events = %d, want 1", delivery, n)
				}
			}
		})
	}
}
