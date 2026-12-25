package store_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store/fake"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

var (
	_ store.ReferralRepository = (*store.PostgresReferralRepo)(nil)
	_ store.ReferralRepository = (*fake.InMemoryReferralRepo)(nil)
)

func openPool(t *testing.T, url string) *pgxpool.Pool {
	t.Helper()
	pool, err := postgres.Open(context.Background(), config.Postgres{URL: url, MaxConns: 5})
	if err != nil {
		t.Fatalf("open pool: %v", err)
	}
	t.Cleanup(pool.Close)
	return pool
}

const paidOrder = 500000

var t0 = time.Date(2026, 11, 6, 3, 0, 0, 0, time.UTC)

func migratedURL(t *testing.T) string {
	t.Helper()
	url := testkit.Schema(t, testkit.SharedPostgres(t))
	if err := migrate.Up(context.Background(), url, store.Migrations()); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	return url
}

func schemaPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	return openPool(t, migratedURL(t))
}

func signup(t testing.TB, r store.ReferralRepository, user, code string, at time.Time) {
	t.Helper()
	err := r.ApplyUserRegistered(context.Background(), store.UserRegisteredInput{
		EventID: "ur-" + user, UserID: user, ReferralCode: code, RegisteredAt: at, At: at, LifetimeCap: 50,
	})
	if err != nil {
		t.Fatalf("ApplyUserRegistered(%s): %v", user, err)
	}
}

func complete(t testing.TB, r store.ReferralRepository, buyer, order string, releaseAt, at time.Time, lifetimeCap int) {
	t.Helper()
	err := r.ApplyOrderCompleted(context.Background(), store.OrderCompletedInput{
		EventID: "oc-" + order, OrderID: order, BuyerID: buyer, CompletedAt: at, ReleaseAt: releaseAt,
		At: at, OrderTotal: paidOrder, RewardXU: 10000, LifetimeCap: lifetimeCap,
	})
	if err != nil {
		t.Fatalf("ApplyOrderCompleted(%s): %v", order, err)
	}
}

func releaseIn(at time.Time, daily, lifetime int) store.ReleaseInput {
	loc, _ := time.LoadLocation("Asia/Ho_Chi_Minh")
	return store.ReleaseInput{At: at, DailyCap: daily, LifetimeCap: lifetime, Location: loc}
}

func migratedPool(t *testing.T) *pgxpool.Pool {
	t.Helper()
	url := testkit.Postgres(t)
	if err := migrate.Up(context.Background(), url, store.Migrations()); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	return openPool(t, url)
}

func TestMigrationsApplyAndPostgresRoundtrip(t *testing.T) {
	ctx := context.Background()
	pool := migratedPool(t)
	r := store.NewPostgresReferralRepo(pool)

	if _, err := r.GetCodeByUser(ctx, "alice"); !errors.Is(err, store.ErrCodeNotFound) {
		t.Fatalf("GetCodeByUser before create = %v, want ErrCodeNotFound", err)
	}
	code, err := r.CreateCode(ctx, "alice", "REFAAAA1111")
	if err != nil || code != "REFAAAA1111" {
		t.Fatalf("CreateCode = %q, %v", code, err)
	}
	again, err := r.CreateCode(ctx, "alice", "REFOTHER")
	if err != nil || again != "REFAAAA1111" {
		t.Fatalf("second CreateCode = %q, %v; want the first code", again, err)
	}
	got, err := r.GetCodeByUser(ctx, "alice")
	if err != nil || got != "REFAAAA1111" {
		t.Fatalf("GetCodeByUser = %q, %v", got, err)
	}
	owner, err := r.OwnerOfCode(ctx, "REFAAAA1111")
	if err != nil || owner != "alice" {
		t.Fatalf("OwnerOfCode = %q, %v", owner, err)
	}
	if _, err := r.OwnerOfCode(ctx, "NOPE"); !errors.Is(err, store.ErrCodeNotFound) {
		t.Fatalf("OwnerOfCode unknown = %v, want ErrCodeNotFound", err)
	}

	signup(t, r, "bob", "REFAAAA1111", t0)
	if n, err := r.CountReferralsByReferrer(ctx, "alice"); err != nil || n != 1 {
		t.Fatalf("CountReferralsByReferrer = %d, %v", n, err)
	}
	ref, err := r.GetReferral(ctx, "bob")
	if err != nil || ref.ReferrerID != "alice" || ref.Status != store.StatusAttributed {
		t.Fatalf("GetReferral(bob) = %+v, %v", ref, err)
	}
	if _, err := r.GetReferral(ctx, "carol"); !errors.Is(err, store.ErrReferralNotFound) {
		t.Fatalf("GetReferral(carol) = %v, want ErrReferralNotFound", err)
	}
	if at, err := r.RegisteredAt(ctx, "bob"); err != nil || !at.Equal(t0) {
		t.Fatalf("RegisteredAt(bob) = %v, %v", at, err)
	}
	if _, err := r.RegisteredAt(ctx, "ghost"); !errors.Is(err, store.ErrNotRegistered) {
		t.Fatalf("RegisteredAt(ghost) = %v, want ErrNotRegistered", err)
	}

	complete(t, r, "bob", "o1", t0.Add(time.Hour), t0, 50)
	tot, err := r.RewardTotals(ctx, "alice")
	if err != nil || tot.PendingXU != 10000 || tot.ReleasedXU != 0 {
		t.Fatalf("RewardTotals(alice) = %+v, %v", tot, err)
	}
	other, err := r.RewardTotals(ctx, "zed")
	if err != nil || other.PendingXU != 0 || other.ReleasedXU != 0 {
		t.Fatalf("RewardTotals(zed) = %+v, %v", other, err)
	}
	list, err := r.ListRewards(ctx, "alice", 10, 0)
	if err != nil || len(list) != 1 {
		t.Fatalf("ListRewards = %d items, %v; want 1", len(list), err)
	}
	if got := list[0].GetRewardReason(); got != referralv1.ReferralRewardReason_REFERRAL_REWARD_REASON_INVITEE_FIRST_ORDER {
		t.Errorf("reward_reason = %s, want INVITEE_FIRST_ORDER", got)
	}
	if none, err := r.ListRewards(ctx, "zed", 10, 0); err != nil || len(none) != 0 {
		t.Fatalf("ListRewards(zed) = %d items, %v; want 0", len(none), err)
	}
}

func redeemIn(referee, code string) store.RedeemInput {
	return store.RedeemInput{RefereeID: referee, Code: code, At: t0.Add(time.Hour), MaxAccountAge: 168 * time.Hour, LifetimeCap: 50}
}

func TestPostgresRedeemTwiceIsAlreadyRedeemed(t *testing.T) {
	ctx := context.Background()
	pool := schemaPool(t)
	r := store.NewPostgresReferralRepo(pool)

	if _, err := r.CreateCode(ctx, "alice", "REFAAAA1111"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateCode(ctx, "carol", "REFCCCC2222"); err != nil {
		t.Fatal(err)
	}
	signup(t, r, "bob", "", t0)
	if err := r.Redeem(ctx, redeemIn("bob", "REFAAAA1111")); err != nil {
		t.Fatalf("first redeem: %v", err)
	}
	err := r.Redeem(ctx, redeemIn("bob", "REFCCCC2222"))
	if !errors.Is(err, store.ErrAlreadyRedeemed) {
		t.Fatalf("second redeem = %v, want ErrAlreadyRedeemed", err)
	}
	var rows int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM referrals WHERE referee_id = $1`, "bob").Scan(&rows); err != nil {
		t.Fatal(err)
	}
	if rows != 1 {
		t.Fatalf("referrals rows for bob = %d, want 1", rows)
	}
}

func TestFakeRedeemTwiceIsAlreadyRedeemed(t *testing.T) {
	ctx := context.Background()
	r := fake.NewInMemoryReferralRepo()
	if _, err := r.CreateCode(ctx, "alice", "REFAAAA1111"); err != nil {
		t.Fatal(err)
	}
	if _, err := r.CreateCode(ctx, "carol", "REFCCCC2222"); err != nil {
		t.Fatal(err)
	}
	signup(t, r, "bob", "", t0)
	if err := r.Redeem(ctx, redeemIn("bob", "REFAAAA1111")); err != nil {
		t.Fatalf("first redeem: %v", err)
	}
	if err := r.Redeem(ctx, redeemIn("bob", "REFCCCC2222")); !errors.Is(err, store.ErrAlreadyRedeemed) {
		t.Fatalf("second redeem = %v, want store.ErrAlreadyRedeemed", err)
	}
}

func TestNewCodeShape(t *testing.T) {
	c := store.NewCode()
	if !strings.HasPrefix(c, "REF") || len(c) != 11 {
		t.Fatalf("NewCode = %q, want REF + 8 chars", c)
	}
}

func TestProductionCodeCannotReachInMemoryRepository(t *testing.T) {
	if _, err := os.Stat(filepath.Join("..", "repository")); !os.IsNotExist(err) {
		t.Fatalf("internal/repository must be deleted (stat err = %v)", err)
	}
	root := filepath.Join("..", "..")
	fakeDir, _ := filepath.Abs(filepath.Join("fake"))
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && (d.Name() == "generated" || d.Name() == ".git") {
			return filepath.SkipDir
		}
		if d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return nil
		}
		abs, _ := filepath.Abs(p)
		if strings.HasPrefix(abs, fakeDir+string(filepath.Separator)) {
			return nil
		}
		b, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		if strings.Contains(string(b), "InMemoryReferralRepo struct") {
			t.Errorf("%s defines an in-memory repository outside internal/store/fake", p)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
