package store_test

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
)

func TestRecordLoginFailureCountsParallelFailures(t *testing.T) {
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	var wg sync.WaitGroup
	for range 20 {
		wg.Go(func() {
			if err := repo.RecordLoginFailure(context.Background(), []byte("k"), mailNow); err != nil {
				t.Error(err)
			}
		})
	}
	wg.Wait()
	if n := intOf(t, pool, `SELECT failures FROM login_throttle`); n != 20 {
		t.Fatalf("failures = %d, want 20", n)
	}
}

func TestLoginThrottleTwinsAgree(t *testing.T) {
	ctx := context.Background()
	pg, memory := store.NewPostgresUserRepository(latestPool(t)), storetest.NewInMemoryUserRepository()
	now := mailNow
	for i, pause := range []time.Duration{0, 0, 0, 0, 0, time.Second, 2 * time.Second, time.Minute, 0, 0, 0, 15 * time.Minute, 15*time.Minute + time.Microsecond, 0} {
		now = now.Add(pause)
		var until [2]time.Time
		for j, repo := range []store.UserRepository{pg, memory} {
			if err := repo.RecordLoginFailure(ctx, []byte("k"), now); err != nil {
				t.Fatal(err)
			}
			var err error
			if until[j], err = repo.LoginBlockedUntil(ctx, []byte("k")); err != nil {
				t.Fatal(err)
			}
		}
		if !until[0].Equal(until[1]) {
			t.Fatalf("failure %d: blocked until %v in postgres, %v in memory", i+1, until[0], until[1])
		}
	}
	if err := pg.ClearLoginFailures(ctx, []byte("other"), []byte("k")); err != nil {
		t.Fatal(err)
	}
	if until, err := pg.LoginBlockedUntil(ctx, []byte("k")); err != nil || !until.IsZero() {
		t.Fatalf("after the clear: %v, %v", until, err)
	}
}

func TestKnownLoginIPWindow(t *testing.T) {
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	seedUser(t, pool, "u-ip", "'{buyer}'")
	confirmAddress(t, pool, "u-ip", "An@example.com")
	for i, e := range []store.LoginEvent{
		{IP: "10.0.0.1", Success: true, CreatedAt: mailNow}, {IP: "10.0.0.2", Success: true, CreatedAt: mailNow.Add(-time.Second)}, {IP: "10.0.0.3", CreatedAt: mailNow},
	} {
		e.ID, e.UserID = fmt.Sprint(i), "u-ip"
		if _, err := store.NewPostgresSessionRepository(pool).RecordLogin(context.Background(), e); err != nil {
			t.Fatal(err)
		}
	}
	phone, email := store.LoginID{Phone: "u-ip"}, store.LoginID{Email: "an@example.com"}
	for _, c := range []struct {
		login store.LoginID
		ip    string
		want  bool
	}{
		{phone, "10.0.0.1", true},
		{email, "10.0.0.1", true},
		{phone, "10.0.0.2", false},
		{phone, "10.0.0.3", false},
		{phone, "", false},
		{store.LoginID{Phone: "other"}, "10.0.0.1", false},
		{store.LoginID{}, "10.0.0.1", false},
	} {
		if got, err := repo.KnownLoginIP(context.Background(), c.login, c.ip, mailNow); err != nil || got != c.want {
			t.Errorf("%+v from %q = %v, %v, want %v", c.login, c.ip, got, err, c.want)
		}
	}
}

func TestPurgeLoginThrottle(t *testing.T) {
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	for key, age := range map[string]time.Duration{"young": 23 * time.Hour, "old": 25 * time.Hour} {
		if err := repo.RecordLoginFailure(context.Background(), []byte(key), mailNow.Add(-age)); err != nil {
			t.Fatal(err)
		}
	}
	if n, err := repo.PurgeLoginThrottle(context.Background(), mailNow.Add(-24*time.Hour), 10); err != nil || n != 1 {
		t.Fatalf("purged %d, %v, want 1", n, err)
	}
	if n := intOf(t, pool, `SELECT count(*) FROM login_throttle WHERE identifier_hmac = 'young'`); n != 1 {
		t.Fatal("the younger row is gone")
	}
}
