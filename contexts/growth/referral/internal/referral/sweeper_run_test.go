package referral_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"log/slog"
	"sync/atomic"
	"testing"
	"testing/synctest"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/referral"
	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
)

type sweepRepo struct {
	store.ReferralRepository
	release      func(call int) (int, error)
	purgeErr     error
	releases     atomic.Int32
	purgedBefore []time.Time
}

func (r *sweepRepo) ReleaseDue(context.Context, store.ReleaseInput) (int, error) {
	return r.release(int(r.releases.Add(1)))
}

func (r *sweepRepo) PurgeProcessedEvents(_ context.Context, before time.Time) (int64, error) {
	r.purgedBefore = append(r.purgedBefore, before)
	return 0, r.purgeErr
}

func TestSweepAlwaysPurgesAndReportsBothErrors(t *testing.T) {
	errRelease, errPurge := errors.New("release failed"), errors.New("purge failed")
	for name, tc := range map[string]struct{ release, purge error }{
		"release fails": {release: errRelease},
		"purge fails":   {purge: errPurge},
		"both fail":     {release: errRelease, purge: errPurge},
	} {
		t.Run(name, func(t *testing.T) {
			repo := &sweepRepo{release: func(int) (int, error) { return 2, tc.release }, purgeErr: tc.purge}
			n, err := referral.NewSweeper(repo, referral.WithConfig(testConfig()), referral.WithClock(func() time.Time { return t0 })).Sweep(context.Background())
			if n != 2 {
				t.Errorf("released = %d, want the 2 rewards released before the error", n)
			}
			if errors.Is(err, errRelease) != (tc.release != nil) || errors.Is(err, errPurge) != (tc.purge != nil) {
				t.Errorf("err = %v, want release=%v purge=%v", err, tc.release, tc.purge)
			}
			if len(repo.purgedBefore) != 1 || !repo.purgedBefore[0].Equal(t0.Add(-168*time.Hour)) {
				t.Errorf("purged before %v, want once before %v", repo.purgedBefore, t0.Add(-168*time.Hour))
			}
		})
	}
}

func runSweeper(ctx context.Context, repo store.ReferralRepository, logs *bytes.Buffer) <-chan error {
	done := make(chan error, 1)
	sweeper := referral.NewSweeper(repo, referral.WithConfig(testConfig()), referral.WithLogger(slog.New(slog.NewJSONHandler(logs, nil))))
	go func() { done <- sweeper.Run(ctx) }()
	return done
}

func wantStopped(t *testing.T, done <-chan error) {
	t.Helper()
	synctest.Wait()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Run = %v, want nil on cancellation", err)
		}
	default:
		t.Error("Run did not return on cancellation")
	}
}

func TestRunLogsAFailedSweepAndContinuesUntilCancelled(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		repo := &sweepRepo{release: func(call int) (int, error) {
			if call == 1 {
				return 2, errors.New("db down")
			}
			return 0, nil
		}}
		var logs bytes.Buffer
		done := runSweeper(ctx, repo, &logs)

		synctest.Wait()
		if n := repo.releases.Load(); n != 1 {
			t.Fatalf("%d sweeps at start, want the first one at once", n)
		}
		time.Sleep(2 * testConfig().SweepInterval)
		synctest.Wait()
		if n := repo.releases.Load(); n != 3 {
			t.Errorf("%d sweeps after two intervals, want 3", n)
		}
		cancel()
		wantStopped(t, done)

		var line struct {
			Level    string `json:"level"`
			Released int    `json:"released"`
			Err      string `json:"err"`
		}
		if err := json.Unmarshal(logs.Bytes(), &line); err != nil {
			t.Fatalf("want exactly one log line, for the failed sweep; got %q: %v", logs.String(), err)
		}
		if line.Level != "ERROR" || line.Released != 2 || line.Err != "db down" {
			t.Errorf("log line = %+v, want an error with released=2 and the cause", line)
		}
	})
}

func TestRunStopsQuietlyWhenCancelledDuringASweep(t *testing.T) {
	synctest.Test(t, func(t *testing.T) {
		ctx, cancel := context.WithCancel(context.Background())
		defer cancel()
		repo := &sweepRepo{release: func(int) (int, error) {
			cancel()
			return 0, context.Canceled
		}}
		var logs bytes.Buffer
		wantStopped(t, runSweeper(ctx, repo, &logs))
		if logs.Len() != 0 {
			t.Errorf("a cancelled sweep logged %q", logs.String())
		}
	})
}
