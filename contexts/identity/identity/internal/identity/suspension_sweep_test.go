package identity_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
)

type failingLift struct {
	*storetest.InMemoryUserRepository
	failFor string
}

func (f *failingLift) LiftExpiredSuspension(ctx context.Context, userID string, now time.Time, changed store.StatusEnqueueFn) (bool, error) {
	if userID == f.failFor {
		return false, errors.New("connection reset by peer")
	}
	return f.InMemoryUserRepository.LiftExpiredSuspension(ctx, userID, now, changed)
}

func TestLiftExpiredSuspensionsGoesOnAfterAFailure(t *testing.T) {
	ctx := context.Background()
	repo := &failingLift{InMemoryUserRepository: storetest.NewInMemoryUserRepository(), failFor: "u-1"}
	for _, id := range []string{"u-0", "u-1", "u-2"} {
		u := store.User{ID: id, Phone: storetest.Phone(id), Status: store.StatusSuspended, StatusUntil: enfNow.Add(-time.Second)}
		if _, err := repo.Create(ctx, u); err != nil {
			t.Fatal(err)
		}
	}
	svc := newSvc(t, repo, storetest.NewInMemorySessionRepository())
	if n, err := svc.LiftExpiredSuspensions(ctx, enfNow, 1); n != 2 || err == nil {
		t.Fatalf("lifted %d, %v, want 2 and the error of the third", n, err)
	}
	repo.failFor = ""
	if n, err := svc.LiftExpiredSuspensions(ctx, enfNow, 1); n != 1 || err != nil {
		t.Fatalf("next sweep lifted %d, %v, want the failed user", n, err)
	}
}

type sweepParts struct{ calls []string }

func (s *sweepParts) LiftExpiredSuspensions(context.Context, time.Time, int) (int, error) {
	s.calls = append(s.calls, "lift")
	return 2, errors.New("one user failed")
}

func (s *sweepParts) PurgeLoginThrottle(_ context.Context, before time.Time, _ int) (int, error) {
	s.calls = append(s.calls, "purge "+sweepNow.Sub(before).String())
	return 0, nil
}

func TestSweeperPurgesAlthoughALiftFailed(t *testing.T) {
	parts := &sweepParts{}
	sweeper := identity.NewSessionSweeper(storetest.NewInMemorySessionRepository(), identity.SessionSweeperConfig{
		SessionRetention: sweepSessionRetention, LoginHistoryRetention: sweepHistoryRetention, Interval: time.Hour, BatchSize: 2,
	}, nil).WithSuspensionLifter(parts).WithThrottlePurger(parts)
	res, err := sweeper.SweepOnce(context.Background(), sweepNow)
	if err == nil || res.Suspensions != 2 || !slices.Equal(parts.calls, []string{"lift", "purge 24h0m0s"}) {
		t.Fatalf("result %+v, %v after %v", res, err, parts.calls)
	}
}
