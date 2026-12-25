package app_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	verificationv1 "github.com/buidangphuc/agora/packages/go/gen/platform/verification/v1"
)

func TestShutdownLeavesTheWholeGraceToRunningCalls(t *testing.T) {
	db := testkit.MigratedDB(t)
	r := startApp(t, settings(t, testkit.FreePort(t), db.App))
	waitServing(t, r)

	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	locker, err := pgx.Connect(ctx, db.Owner)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = locker.Close(context.Background()) }()
	lock, err := locker.Begin(ctx)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := lock.Exec(ctx, "LOCK TABLE kyc_submissions IN ACCESS EXCLUSIVE MODE"); err != nil {
		t.Fatal(err)
	}
	call := make(chan error, 1)
	go func() {
		_, err := verificationv1.NewVerificationServiceClient(r.conn).GetPublicBadges(ctx, &verificationv1.GetPublicBadgesRequest{UserIds: []string{"u-1"}})
		call <- err
	}()
	testkit.Eventually(t, 20*time.Second, func() bool {
		var waiting int
		if err := lock.QueryRow(ctx, "SELECT count(*) FROM pg_locks WHERE NOT granted AND relation = 'kyc_submissions'::regclass").Scan(&waiting); err != nil {
			t.Fatal(err)
		}
		return waiting > 0
	})

	r.cancel()
	time.Sleep(4600 * time.Millisecond)
	if err := lock.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
	if err := <-call; err != nil {
		t.Errorf("a call that ended within SHUTDOWN_GRACE failed: %v", err)
	}
	<-r.done
	if r.err != nil {
		t.Errorf("Run = %v, want nil", r.err)
	}
}
