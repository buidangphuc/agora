package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	sdkconfig "github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
	referralv1 "github.com/buidangphuc/agora/packages/go/gen/platform/referral/v1"
)

func TestShutdownLeavesTheWholeGraceToRunningCalls(t *testing.T) {
	url := testkit.Schema(t, testkit.SharedPostgres(t))
	if err := migrate.Up(context.Background(), url, store.Migrations()); err != nil {
		t.Fatalf("migrate: %v", err)
	}
	s := settings(testkit.FreePort(t), "local", sdkconfig.Postgres{URL: url})
	s.ShutdownGrace = 5 * time.Second
	r := startApp(t, s)
	waitServing(t, r)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	locker, err := pgx.Connect(ctx, url)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = locker.Close(context.Background()) }()
	lock, err := locker.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lock.Exec(ctx, "LOCK TABLE referral_codes IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	call := make(chan error, 1)
	go func() {
		_, err := referralv1.NewReferralServiceClient(r.conn).CreateReferralCode(principal(ctx, "alice"), &referralv1.CreateReferralCodeRequest{})
		call <- err
	}()
	testkit.Eventually(t, 20*time.Second, func() bool {
		var waiting int
		if err := lock.QueryRow(ctx, "SELECT count(*) FROM pg_locks WHERE NOT granted AND relation = 'referral_codes'::regclass").Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		return waiting > 0
	})

	r.cancel()
	time.Sleep(s.ShutdownGrace - 400*time.Millisecond)
	if err := lock.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-call; err != nil {
		t.Errorf("a call that ended within SHUTDOWN_GRACE failed: %v", err)
	}
	r.stop(t)
	if r.err != nil {
		t.Errorf("Run = %v, want nil", r.err)
	}
}
