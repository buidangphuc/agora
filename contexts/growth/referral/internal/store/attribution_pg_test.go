package store_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store/fake"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

const (
	typeAttributed = "platform.referral.v1.ReferralAttributed"
	typeReleased   = "platform.referral.v1.ReferralRewardReleased"
)

func count(t *testing.T, pool *pgxpool.Pool, sql string, args ...any) int {
	t.Helper()
	var n int
	if err := pool.QueryRow(context.Background(), sql, args...).Scan(&n); err != nil {
		t.Fatalf("%s: %v", sql, err)
	}
	return n
}

func installOutboxFailure(t *testing.T, pool *pgxpool.Pool, when string) {
	t.Helper()
	sql := `CREATE OR REPLACE FUNCTION referral_outbox_fail() RETURNS trigger AS $$
BEGIN RAISE EXCEPTION 'outbox unavailable'; END $$ LANGUAGE plpgsql;
CREATE TRIGGER referral_outbox_fail BEFORE INSERT ON referral_outbox_events
FOR EACH ROW ` + when + ` EXECUTE FUNCTION referral_outbox_fail();`
	if _, err := pool.Exec(context.Background(), sql); err != nil {
		t.Fatalf("install failing trigger: %v", err)
	}
}

func removeOutboxFailure(t *testing.T, pool *pgxpool.Pool) {
	t.Helper()
	if _, err := pool.Exec(context.Background(), `DROP TRIGGER referral_outbox_fail ON referral_outbox_events`); err != nil {
		t.Fatalf("drop failing trigger: %v", err)
	}
}

func TestAttributionRollsBackWithOutbox(t *testing.T) {
	ctx := context.Background()
	db := testkit.MigratedDB(t)
	pool, owner := openPool(t, db.App), openPool(t, db.Owner)
	r := store.NewPostgresReferralRepo(pool)
	if _, err := r.CreateCode(ctx, "alice", "REFAAAA1111"); err != nil {
		t.Fatal(err)
	}
	installOutboxFailure(t, owner, "")

	in := store.UserRegisteredInput{EventID: "ev-1", UserID: "bob", ReferralCode: "REFAAAA1111", RegisteredAt: t0, At: t0, LifetimeCap: 50}
	if err := r.ApplyUserRegistered(ctx, in); err == nil {
		t.Fatal("ApplyUserRegistered succeeded although the outbox insert failed")
	}
	if n := count(t, pool, `SELECT count(*) FROM referrals`); n != 0 {
		t.Fatalf("referrals rows = %d after rollback, want 0", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM referral_processed_events`); n != 0 {
		t.Fatalf("processed events = %d after rollback, want 0 so the event is retried", n)
	}

	removeOutboxFailure(t, owner)
	if err := r.ApplyUserRegistered(ctx, in); err != nil {
		t.Fatalf("retry: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM referrals WHERE referee_id = 'bob'`); n != 1 {
		t.Fatalf("referrals rows after retry = %d, want 1", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM referral_outbox_events WHERE event_type = $1`, typeAttributed); n != 1 {
		t.Fatalf("outbox rows after retry = %d, want 1", n)
	}
}

func TestLifetimeCapHoldsUnderConcurrency(t *testing.T) {
	ctx := context.Background()
	pool := schemaPool(t)
	r := store.NewPostgresReferralRepo(pool)
	if _, err := r.CreateCode(ctx, "alice", "REFAAAA1111"); err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 49; i++ {
		u := fmt.Sprintf("seed%02d", i)
		signup(t, r, u, "REFAAAA1111", t0)
		complete(t, r, u, "so-"+u, t0.Add(time.Hour), t0, 50)
	}
	signup(t, r, "bob", "REFAAAA1111", t0)
	signup(t, r, "carol", "REFAAAA1111", t0)

	var wg sync.WaitGroup
	start := make(chan struct{})
	for _, buyer := range []string{"bob", "carol"} {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			_ = r.ApplyOrderCompleted(ctx, store.OrderCompletedInput{
				EventID: "oc-" + buyer, OrderID: "o-" + buyer, BuyerID: buyer, CompletedAt: t0,
				ReleaseAt: t0.Add(time.Hour), At: t0, RewardXU: 10000, LifetimeCap: 50,
			})
		}()
	}
	close(start)
	wg.Wait()

	if n := count(t, pool, `SELECT count(*) FROM referral_rewards WHERE status <> 'VOID'`); n != 50 {
		t.Fatalf("non-void rewards = %d, want exactly 50", n)
	}
	qualified := count(t, pool, `SELECT count(*) FROM referrals WHERE referee_id IN ('bob','carol') AND status = 'QUALIFIED'`)
	capped := count(t, pool, `SELECT count(*) FROM referrals WHERE referee_id IN ('bob','carol') AND status = 'CAPPED'`)
	if qualified != 1 || capped != 1 {
		t.Fatalf("qualified=%d capped=%d, want 1 and 1", qualified, capped)
	}
}

func dueReward(t *testing.T, r store.ReferralRepository, referrer, code, referee, order string) {
	t.Helper()
	if _, err := r.CreateCode(context.Background(), referrer, code); err != nil {
		t.Fatal(err)
	}
	signup(t, r, referee, code, t0)
	complete(t, r, referee, order, t0.Add(time.Hour), t0, 50)
}

func TestReleaseAndVoidAreMutuallyExclusive(t *testing.T) {
	ctx := context.Background()
	pool := schemaPool(t)
	r := store.NewPostgresReferralRepo(pool)
	now := t0.Add(2 * time.Hour)

	for i := 0; i < 20; i++ {
		referrer, referee, order := fmt.Sprintf("a%d", i), fmt.Sprintf("b%d", i), fmt.Sprintf("o%d", i)
		dueReward(t, r, referrer, fmt.Sprintf("REF%08d", i), referee, order)

		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			_, _ = r.ReleaseDue(ctx, releaseIn(now, 5, 50))
		}()
		go func() {
			defer wg.Done()
			<-start
			_ = r.ApplyReturnsClosed(ctx, store.ReturnsClosedInput{EventID: "rc-" + order, OrderID: order, ClosedAt: now, AllGoodsUndone: true, At: now})
		}()
		close(start)
		wg.Wait()

		rw, err := r.GetRewardByOrder(ctx, order)
		if err != nil {
			t.Fatal(err)
		}
		ref, err := r.GetReferral(ctx, referee)
		if err != nil {
			t.Fatal(err)
		}
		released := count(t, pool, `SELECT count(*) FROM referral_outbox_events WHERE event_type = $1 AND aggregate_id = $2`, typeReleased, referee)
		if rw.Status != store.RewardVoid || released != 0 || ref.Status != store.StatusAttributed {
			t.Fatalf("iteration %d: reward %s with %d release rows, referral %s; want VOID, none and ATTRIBUTED", i, rw.Status, released, ref.Status)
		}
	}
}

func TestACompletionAfterTheClosingIsNotStuck(t *testing.T) {
	onEachBackend(t, func(t *testing.T, b *backend) {
		mustCode(t, b.repo, "alice", "REFAAAA1111")
		signup(t, b.repo, "bob", "REFAAAA1111", t0)
		signup(t, b.repo, "carol", "REFAAAA1111", t0)
		closeOrder(t, b.repo, "o1", true)
		closeOrder(t, b.repo, "o2", false)

		complete(t, b.repo, "bob", "o1", t0.Add(time.Hour), t0, 50)
		complete(t, b.repo, "carol", "o2", t0.Add(time.Hour), t0, 50)

		if _, err := b.repo.GetRewardByOrder(context.Background(), "o1"); !errors.Is(err, store.ErrRewardNotFound) {
			t.Errorf("reward of the order closed with all goods undone = %v, want none", err)
		}
		if ref, err := b.repo.GetReferral(context.Background(), "bob"); err != nil || ref.Status != store.StatusAttributed {
			t.Errorf("referral of bob = %s, %v; want ATTRIBUTED", ref.Status, err)
		}
		sweepAt(t, b.repo, t0, 1)
		requireStatus(t, b.repo, "o2", store.RewardReleased, store.StatusRewarded)
	})
}

func TestACompletionRacingItsClosingIsNotStuck(t *testing.T) {
	ctx := context.Background()
	pool := schemaPool(t)
	r := store.NewPostgresReferralRepo(pool)
	for i := 0; i < 20; i++ {
		referee, order, code := fmt.Sprintf("b%d", i), fmt.Sprintf("o%d", i), fmt.Sprintf("REF%08d", i)
		mustCode(t, r, fmt.Sprintf("a%d", i), code)
		signup(t, r, referee, code, t0)
		allUndone := i%2 == 0

		var wg sync.WaitGroup
		start := make(chan struct{})
		wg.Add(2)
		go func() {
			defer wg.Done()
			<-start
			complete(t, r, referee, order, t0.Add(time.Hour), t0, 50)
		}()
		go func() {
			defer wg.Done()
			<-start
			closeOrder(t, r, order, allUndone)
		}()
		close(start)
		wg.Wait()

		rw, err := r.GetRewardByOrder(ctx, order)
		switch {
		case allUndone && err == nil && rw.Status != store.RewardVoid:
			t.Fatalf("iteration %d: reward %s after a closing with all goods undone", i, rw.Status)
		case !allUndone && (err != nil || rw.ReturnsClosedAt == nil):
			t.Fatalf("iteration %d: reward %+v, %v; want it freed", i, rw, err)
		}
	}
}

func TestClosedOrdersOlderThanSevenDaysArePurged(t *testing.T) {
	ctx := context.Background()
	pool := schemaPool(t)
	r := store.NewPostgresReferralRepo(pool)
	now := t0.Add(30 * 24 * time.Hour)
	for order, age := range map[string]time.Duration{"old": 8 * 24 * time.Hour, "fresh": 6 * 24 * time.Hour} {
		err := r.ApplyReturnsClosed(ctx, store.ReturnsClosedInput{EventID: "rc-" + order, OrderID: order, ClosedAt: now.Add(-age), At: now.Add(-age)})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.PurgeProcessedEvents(ctx, now.Add(-7*24*time.Hour)); err != nil {
		t.Fatalf("purge: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM referral_closed_orders WHERE order_id = 'old'`); n != 0 {
		t.Errorf("old closed order survived the purge")
	}
	if n := count(t, pool, `SELECT count(*) FROM referral_closed_orders WHERE order_id = 'fresh'`); n != 1 {
		t.Errorf("fresh closed order was purged")
	}
}

func TestConcurrentSweepReleasesOnce(t *testing.T) {
	ctx := context.Background()
	pool := schemaPool(t)
	r := store.NewPostgresReferralRepo(pool)
	dueReward(t, r, "alice", "REFAAAA1111", "bob", "o1")
	closeOrder(t, r, "o1", false)
	now := t0.Add(2 * time.Hour)

	var wg sync.WaitGroup
	start := make(chan struct{})
	var mu sync.Mutex
	total := 0
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			n, _ := r.ReleaseDue(ctx, releaseIn(now, 5, 50))
			mu.Lock()
			total += n
			mu.Unlock()
		}()
	}
	close(start)
	wg.Wait()

	if total != 1 {
		t.Fatalf("sweeps reported %d releases, want 1", total)
	}
	if n := count(t, pool, `SELECT count(*) FROM referral_outbox_events WHERE event_type = $1`, typeReleased); n != 1 {
		t.Fatalf("ReferralRewardReleased outbox rows = %d, want 1", n)
	}
}

func TestReleaseRollsBackWithOutbox(t *testing.T) {
	ctx := context.Background()
	db := testkit.MigratedDB(t)
	pool, owner := openPool(t, db.App), openPool(t, db.Owner)
	r := store.NewPostgresReferralRepo(pool)
	dueReward(t, r, "alice", "REFAAAA1111", "bob", "o1")
	closeOrder(t, r, "o1", false)
	now := t0.Add(2 * time.Hour)

	installOutboxFailure(t, owner, "WHEN (NEW.event_type = '"+typeReleased+"')")
	_, _ = r.ReleaseDue(ctx, releaseIn(now, 5, 50))

	rw, err := r.GetRewardByOrder(ctx, "o1")
	if err != nil {
		t.Fatal(err)
	}
	ref, _ := r.GetReferral(ctx, "bob")
	if rw.Status != store.RewardPending || rw.ReleasedAt != nil || ref.Status != store.StatusQualified {
		t.Fatalf("after failed release: reward %s released_at=%v referral %s", rw.Status, rw.ReleasedAt, ref.Status)
	}

	removeOutboxFailure(t, owner)
	n, err := r.ReleaseDue(ctx, releaseIn(now.Add(time.Minute), 5, 50))
	if err != nil || n != 1 {
		t.Fatalf("retry sweep = %d, %v; want 1 release", n, err)
	}
	if rw, _ = r.GetRewardByOrder(ctx, "o1"); rw.Status != store.RewardReleased {
		t.Fatalf("reward after retry = %s, want RELEASED", rw.Status)
	}
}

func TestInitialMigrationSetsDefaultsChecksAndIndexes(t *testing.T) {
	ctx := context.Background()
	pool := schemaPool(t)
	execAll(t, pool,
		`INSERT INTO referrals (referrer_id, referee_id, code) VALUES ('alice', 'bob', 'REFAAAA1111')`,
		`INSERT INTO referral_rewards (id, user_id, amount, reason, release_at) VALUES ('rwd_1', 'alice', 10000, 'invitee_first_order', now())`)
	if n := count(t, pool, `SELECT count(*) FROM referrals WHERE status = 'ATTRIBUTED' AND attributed_at IS NOT NULL`); n != 1 {
		t.Errorf("a new referral is not ATTRIBUTED by default")
	}
	if n := count(t, pool, `SELECT count(*) FROM referral_rewards WHERE status = 'PENDING' AND released_at IS NULL`); n != 1 {
		t.Errorf("a new reward is not PENDING by default")
	}
	for _, q := range []string{
		`UPDATE referrals SET status = 'OTHER'`,
		`UPDATE referral_rewards SET status = 'OTHER'`,
		`UPDATE referral_rewards SET reason = 'other'`,
	} {
		if _, err := pool.Exec(ctx, q); err == nil {
			t.Errorf("%s was accepted, want a check violation", q)
		}
	}
	for _, idx := range []struct{ table, cols string }{
		{"referral_rewards", "status, returns_closed_at, id"},
		{"referral_rewards", "user_id, released_at"},
		{"share_links", "target_type, target_id"},
	} {
		var n int
		err := pool.QueryRow(ctx, `SELECT count(*) FROM pg_indexes WHERE tablename = $1 AND indexdef LIKE '%('||$2||')%'`, idx.table, idx.cols).Scan(&n)
		if err != nil || n == 0 {
			t.Errorf("no index on %s (%s): n=%d err=%v", idx.table, idx.cols, n, err)
		}
	}
}

func TestProcessedEventsOlderThanSevenDaysArePurged(t *testing.T) {
	ctx := context.Background()
	pool := schemaPool(t)
	r := store.NewPostgresReferralRepo(pool)
	now := t0.Add(30 * 24 * time.Hour)
	for id, age := range map[string]time.Duration{"old": 8 * 24 * time.Hour, "fresh": 6 * 24 * time.Hour} {
		err := r.ApplyUserRegistered(ctx, store.UserRegisteredInput{EventID: id, UserID: "u-" + id, RegisteredAt: now.Add(-age), At: now.Add(-age), LifetimeCap: 50})
		if err != nil {
			t.Fatal(err)
		}
	}
	if _, err := r.PurgeProcessedEvents(ctx, now.Add(-7*24*time.Hour)); err != nil {
		t.Fatalf("purge: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM referral_processed_events WHERE event_id = 'old'`); n != 0 {
		t.Errorf("old processed event survived the purge")
	}
	if n := count(t, pool, `SELECT count(*) FROM referral_processed_events WHERE event_id = 'fresh'`); n != 1 {
		t.Errorf("fresh processed event was purged")
	}
}

func TestPostgresRedeemAfterACompletedOrderIsRefusedAndWritesNothing(t *testing.T) {
	ctx := context.Background()
	pool := schemaPool(t)
	r := store.NewPostgresReferralRepo(pool)
	if _, err := r.CreateCode(ctx, "alice", "REFAAAA1111"); err != nil {
		t.Fatal(err)
	}
	signup(t, r, "erin", "", t0)
	complete(t, r, "erin", "o1", t0.Add(time.Hour), t0, 50)

	if err := r.Redeem(ctx, redeemIn("erin", "REFAAAA1111")); !errors.Is(err, store.ErrNotEligible) {
		t.Fatalf("Redeem after a completed order = %v, want ErrNotEligible", err)
	}
	for _, table := range []string{"referrals", "referral_rewards", "referral_outbox_events"} {
		if n := count(t, pool, `SELECT count(*) FROM `+table); n != 0 {
			t.Errorf("%s rows = %d, want 0", table, n)
		}
	}
}

func TestPostgresDailyCapDefersARewardAndVoidedRewardsAreNotListed(t *testing.T) {
	ctx := context.Background()
	pool := schemaPool(t)
	r := store.NewPostgresReferralRepo(pool)
	if _, err := r.CreateCode(ctx, "alice", "REFAAAA1111"); err != nil {
		t.Fatal(err)
	}
	for _, id := range []string{"1", "2", "3", "4"} {
		signup(t, r, "b"+id, "REFAAAA1111", t0)
		complete(t, r, "b"+id, "o"+id, t0.Add(time.Hour), t0, 50)
	}
	for _, order := range []string{"o1", "o2", "o3"} {
		closeOrder(t, r, order, false)
	}
	closeOrder(t, r, "o4", true)
	listed := func() map[referralv1.ReferralRewardStatus]int {
		rewards, err := r.ListRewards(ctx, "alice", 10, 0)
		if err != nil {
			t.Fatal(err)
		}
		out := map[referralv1.ReferralRewardStatus]int{}
		for _, rw := range rewards {
			out[rw.GetStatus()]++
		}
		return out
	}

	day1 := t0.Add(2 * time.Hour)
	if n, err := r.ReleaseDue(ctx, releaseIn(day1, 2, 50)); err != nil || n != 2 {
		t.Fatalf("first sweep = %d, %v; want 2 releases under a daily cap of 2", n, err)
	}
	if n, err := r.ReleaseDue(ctx, releaseIn(day1.Add(time.Minute), 2, 50)); err != nil || n != 0 {
		t.Fatalf("same day sweep = %d, %v; want 0", n, err)
	}
	want := map[referralv1.ReferralRewardStatus]int{
		referralv1.ReferralRewardStatus_REFERRAL_REWARD_STATUS_RELEASED: 2,
		referralv1.ReferralRewardStatus_REFERRAL_REWARD_STATUS_PENDING:  1,
	}
	if got := listed(); !maps.Equal(got, want) {
		t.Fatalf("listed = %v, want %v and no voided reward", got, want)
	}
	if tot, err := r.RewardTotals(ctx, "alice"); err != nil || tot.PendingXU != 10000 || tot.ReleasedXU != 20000 {
		t.Fatalf("RewardTotals = %+v, %v; want pending 10000 released 20000", tot, err)
	}
	if n, err := r.ReleaseDue(ctx, releaseIn(day1.Add(24*time.Hour), 2, 50)); err != nil || n != 1 {
		t.Fatalf("next day sweep = %d, %v; want the deferred reward", n, err)
	}
}

func TestALaterSignupEventDoesNotMakeTheAccountYounger(t *testing.T) {
	repos := map[string]interface {
		ApplyUserRegistered(context.Context, store.UserRegisteredInput) error
		RegisteredAt(context.Context, string) (time.Time, error)
	}{"postgres": store.NewPostgresReferralRepo(schemaPool(t)), "fake": fake.NewInMemoryReferralRepo()}
	for name, r := range repos {
		t.Run(name, func(t *testing.T) {
			for i, step := range []struct{ event, want time.Time }{
				{t0, t0},
				{t0.Add(48 * time.Hour), t0},
				{t0.Add(-time.Hour), t0.Add(-time.Hour)},
			} {
				in := store.UserRegisteredInput{EventID: fmt.Sprintf("ev-%d", i), UserID: "bob", RegisteredAt: step.event, At: t0, LifetimeCap: 50}
				if err := r.ApplyUserRegistered(t.Context(), in); err != nil {
					t.Fatal(err)
				}
				if got, err := r.RegisteredAt(t.Context(), "bob"); err != nil || !got.Equal(step.want) {
					t.Fatalf("after event %d: registered_at = %v err=%v, want %v", i, got, err, step.want)
				}
			}
		})
	}
}

func TestTheClosingOfACancelledOrderChangesNoReward(t *testing.T) {
	ctx := context.Background()
	pool := schemaPool(t)
	r := store.NewPostgresReferralRepo(pool)
	dueReward(t, r, "alice", "REFAAAA1111", "bob", "o-completed")
	mustCode(t, r, "dave", "REFBBBB2222")
	signup(t, r, "carol", "REFBBBB2222", t0)
	events := count(t, pool, `SELECT count(*) FROM referral_outbox_events`)

	closeOrder(t, r, "o-cancelled", true)

	if n := count(t, pool, `SELECT count(*) FROM referral_closed_orders WHERE order_id = 'o-cancelled' AND all_goods_undone`); n != 1 {
		t.Fatalf("%d closings stored", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM referral_rewards`); n != 1 {
		t.Fatalf("%d rewards, want the one of the completed order", n)
	}
	rw, err := r.GetRewardByOrder(ctx, "o-completed")
	if err != nil || rw.Status != store.RewardPending || rw.ReturnsClosedAt != nil {
		t.Fatalf("reward of the other order = %+v, %v", rw, err)
	}
	ref, err := r.GetReferral(ctx, "carol")
	if err != nil || ref.Status != store.StatusAttributed {
		t.Fatalf("referral of carol = %s, %v", ref.Status, err)
	}
	if n := count(t, pool, `SELECT count(*) FROM referral_outbox_events`); n != events {
		t.Fatalf("%d outbox rows, want %d", n, events)
	}
}
