package store_test

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func TestAccountStatsWeeks(t *testing.T) {
	pool := latestPool(t)
	sunday := time.Date(2026, 12, 13, 16, 59, 59, 0, time.UTC)
	for _, a := range []struct {
		id, roles string
		created   time.Time
	}{
		{"u-before", "'{buyer}'", sunday.AddDate(0, 0, -7)},
		{"u-sunday", "'{buyer}'", sunday},
		{"u-monday", "'{seller}'", sunday.Add(time.Second)},
		{"u-late", "'{buyer,seller}'", sunday.AddDate(0, 0, 14).Add(time.Second)},
		{"u-after", "'{buyer}'", sunday.AddDate(0, 0, 21).Add(time.Second)},
		{"u-admin", "'{admin}'", sunday},
		{"u-labeler", "'{labeler}'", sunday},
		{"u-erased", "'{}'", sunday.AddDate(0, 0, -1)},
	} {
		seedUser(t, pool, a.id, a.roles)
		execAll(t, pool, `UPDATE users SET created_at = $2 WHERE id = $1`, a.id, a.created)
	}
	execAll(t, pool, `UPDATE users SET status = 'deleted' WHERE id = 'u-erased'`)
	got, err := store.NewPostgresUserRepository(pool).AccountStats(context.Background(), sunday, 4)
	if err != nil {
		t.Fatal(err)
	}
	want := []store.AccountWeek{{Week: "2026-12-07", New: 2}, {Week: "2026-12-14", New: 1}, {Week: "2026-12-21"}, {Week: "2026-12-28", New: 1}}
	if !slices.Equal(got.Weeks, want) {
		t.Fatalf("weeks = %+v, want %+v", got.Weeks, want)
	}
}

func TestAccountStatsPersonalisation(t *testing.T) {
	pool := latestPool(t)
	repo := store.NewPostgresUserRepository(pool)
	answer := func(id, purpose string, granted bool) {
		t.Helper()
		if err := repo.AppendConsents(context.Background(), id, []store.ConsentInput{{Purpose: purpose, Granted: granted, Version: "1", Source: "banner"}}); err != nil {
			t.Fatal(err)
		}
	}
	for _, id := range []string{"u-yes", "u-changed", "u-analytics", "u-silent", "u-erased"} {
		seedUser(t, pool, id, "'{buyer}'")
	}
	seedUser(t, pool, "u-admin", "'{admin}'")
	answer("u-yes", "PERSONALIZATION", true)
	answer("u-changed", "PERSONALIZATION", true)
	answer("u-changed", "PERSONALIZATION", false)
	answer("u-analytics", "ANALYTICS", true)
	answer("u-erased", "PERSONALIZATION", true)
	answer("u-admin", "PERSONALIZATION", true)
	execAll(t, pool, `UPDATE users SET status = 'deleted' WHERE id = 'u-erased'`)
	got, err := repo.AccountStats(context.Background(), time.Now(), 1)
	if err != nil {
		t.Fatal(err)
	}
	if got.Accepted != 1 || got.Refused != 1 || got.NoAnswer != 2 {
		t.Fatalf("answers = %+v, want 1 accepted, 1 refused, 2 without an answer", got)
	}
}
