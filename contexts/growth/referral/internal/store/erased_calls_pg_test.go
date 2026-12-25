package store_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/sharelink"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
)

var callsOfAUser = map[string]struct {
	call func(*pgxpool.Pool) error
	rows string
}{
	"create a referral code": {
		call: func(p *pgxpool.Pool) error {
			_, err := store.NewPostgresReferralRepo(p).CreateCode(context.Background(), "U", "REFU")
			return err
		},
		rows: `SELECT code FROM referral_codes WHERE user_id = 'U'`,
	},
	"redeem a referral code": {
		call: func(p *pgxpool.Pool) error {
			return store.NewPostgresReferralRepo(p).Redeem(context.Background(), store.RedeemInput{
				RefereeID: "U", Code: "REFOWNER", At: t0, MaxAccountAge: time.Hour, LifetimeCap: 50,
			})
		},
		rows: `SELECT code FROM referrals WHERE referee_id = 'U'`,
	},
	"create a share link": {
		call: func(p *pgxpool.Pool) error {
			_, err := store.NewPostgresShareLinkRepo(p).Create(context.Background(), &sharelink.ShareLink{
				ShortCode: "new", TargetType: "listing", TargetID: "l1", CreatedBy: "U",
			})
			return err
		},
		rows: `SELECT short_code FROM share_links WHERE created_by = 'U'`,
	},
}

func seedCalls(t *testing.T) *pgxpool.Pool {
	t.Helper()
	pool := schemaPool(t)
	execAll(t, pool,
		`INSERT INTO referral_codes (user_id, code) VALUES ('owner', 'REFOWNER')`,
		`INSERT INTO referral_accounts (user_id, registered_at) VALUES ('U', '2026-11-06T03:00:00Z')`,
		`INSERT INTO share_links (short_code, target_type, target_id, created_by) VALUES ('old', 'listing', 'l1', 'U')`)
	return pool
}

func TestACallDuringTheErasureOfItsUserStoresNothing(t *testing.T) {
	for name, tc := range callsOfAUser {
		t.Run(name, func(t *testing.T) {
			pool := seedCalls(t)
			release := holdRows(t, pool, `SELECT 1 FROM share_links WHERE short_code = 'old' FOR UPDATE`)
			erasure := inBackground(func() error { return store.NewPostgresReferralRepo(pool).EraseUser(context.Background(), "U") })
			waitBlockedOrDone(t, pool, 1, erasure)
			call := inBackground(func() error { return tc.call(pool) })
			waitBlockedOrDone(t, pool, 2, call)
			release()

			if err := resultOf(t, "erasure", erasure); err != nil {
				t.Fatalf("EraseUser: %v", err)
			}
			if err := resultOf(t, name, call); err == nil || err.Error() != "user is erased" {
				t.Errorf("%s = %v, want the erased refusal", name, err)
			}
			if got := snapshot(t, pool, tc.rows); got != "" {
				t.Errorf("%s stored %s for the erased user", name, got)
			}
		})
	}
}

func TestTheCallsWorkForAUserWhoIsNotErased(t *testing.T) {
	for name, tc := range callsOfAUser {
		t.Run(name, func(t *testing.T) {
			pool := seedCalls(t)
			if err := store.NewPostgresReferralRepo(pool).EraseUser(context.Background(), "somebody-else"); err != nil {
				t.Fatal(err)
			}
			if err := tc.call(pool); err != nil {
				t.Errorf("%s = %v, want success", name, err)
			}
		})
	}
}

func TestAnAnonymousShareLinkNeedsNoUser(t *testing.T) {
	pool := seedCalls(t)
	if err := store.NewPostgresReferralRepo(pool).EraseUser(context.Background(), "U"); err != nil {
		t.Fatal(err)
	}
	link := &sharelink.ShareLink{ShortCode: "anon", TargetType: "listing", TargetID: "l1"}
	if _, err := store.NewPostgresShareLinkRepo(pool).Create(context.Background(), link); err != nil {
		t.Errorf("an anonymous link = %v, want success", err)
	}
}
