package store_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func TestRevokeSessionOfAnotherUserIsNotFoundAndKeepsItLive_Postgres(t *testing.T) {
	ctx := context.Background()
	pool := latestPool(t)
	seedUser(t, pool, "u-own-caller", "'{buyer}'")
	seedUser(t, pool, "u-own-owner", "'{buyer}'")
	repo := store.NewPostgresSessionRepository(pool)
	s := liveSession(ctx, t, repo, "u-own-owner", "own-hash", time.Now().Add(-time.Hour))

	if err := repo.RevokeSession(ctx, s.ID, "u-own-caller", okEv("own-probe")); !errors.Is(err, store.ErrSessionNotFound) {
		t.Errorf("RevokeSession of another user's session = %v, want ErrSessionNotFound", err)
	}
	if n := intOf(t, pool, `SELECT count(*) FROM sessions WHERE id = $1 AND NOT revoked AND revoked_at IS NULL AND refresh_hash = 'own-hash'`, s.ID); n != 1 {
		t.Error("the owner's session is no longer live with its refresh hash")
	}
	if n := intOf(t, pool, `SELECT count(*) FROM identity_outbox_events`); n != 0 {
		t.Errorf("outbox rows after a refused revoke = %d, want 0", n)
	}

	if err := repo.RevokeSession(ctx, s.ID, "u-own-owner", okEv("own-revoke")); err != nil {
		t.Fatalf("the owner's revoke: %v", err)
	}
	if n := intOf(t, pool, `SELECT count(*) FROM sessions WHERE id = $1 AND revoked AND refresh_hash IS NULL`, s.ID); n != 1 {
		t.Error("the owner's revoke left the session live")
	}
	if n := intOf(t, pool, `SELECT count(*) FROM identity_outbox_events`); n != 1 {
		t.Errorf("outbox rows after the owner's revoke = %d, want 1", n)
	}
}

func TestListLoginHistoryPagesAndCountsOnlyTheCallersEvents_Postgres(t *testing.T) {
	ctx := context.Background()
	pool := latestPool(t)
	repo := store.NewPostgresSessionRepository(pool)
	events := map[string]int{"u-hist-a": 7, "u-hist-b": 4}
	base := time.Date(2026, 12, 1, 9, 0, 0, 0, time.UTC)
	want := map[string][]store.LoginEvent{}
	for user := range events {
		seedUser(t, pool, user, "'{buyer}'")
	}
	for i := range 7 {
		for user, count := range events {
			if i >= count {
				continue
			}
			e := store.LoginEvent{
				ID: fmt.Sprintf("%s-%d", user, i), UserID: user, IP: fmt.Sprintf("10.0.0.%d", i),
				UserAgent: "agent of " + user, Success: i%2 == 0, CreatedAt: base.Add(time.Duration(i/2) * time.Minute),
			}
			if _, err := repo.RecordLogin(ctx, e); err != nil {
				t.Fatalf("record login: %v", err)
			}
			want[user] = append(want[user], e)
		}
	}

	const limit = 2
	for user, count := range events {
		slices.Reverse(want[user])
		var got []store.LoginEvent
		for offset := 0; offset < count+limit; offset += limit {
			page, total, err := repo.ListLoginHistory(ctx, user, limit, offset)
			if err != nil {
				t.Fatalf("list login history: %v", err)
			}
			if total != int64(count) {
				t.Errorf("%s: total at offset %d = %d, want %d", user, offset, total, count)
			}
			if len(page) > limit {
				t.Errorf("%s: page at offset %d has %d events, limit is %d", user, offset, len(page), limit)
			}
			got = append(got, page...)
		}
		same := func(a, b store.LoginEvent) bool {
			at, bt := a.CreatedAt, b.CreatedAt
			a.CreatedAt, b.CreatedAt = time.Time{}, time.Time{}
			return a == b && at.Equal(bt)
		}
		if !slices.EqualFunc(got, want[user], same) {
			t.Errorf("%s: paged history = %+v, want %+v", user, got, want[user])
		}
	}
}
