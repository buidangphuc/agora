package store_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
)

func dueRewards(t *testing.T, r store.ReferralRepository, n int, at time.Time) {
	t.Helper()
	mustCode(t, r, "alice", "REFAAAA1111")
	for i := 1; i <= n; i++ {
		referee := fmt.Sprintf("ref%d", i)
		signup(t, r, referee, "REFAAAA1111", at)
		complete(t, r, referee, fmt.Sprintf("o%d", i), at.Add(time.Duration(i)*time.Second), at, 50)
		closeOrder(t, r, fmt.Sprintf("o%d", i), false)
	}
}

func mustRelease(t *testing.T, r store.ReferralRepository, in store.ReleaseInput, want int) {
	t.Helper()
	if got, err := r.ReleaseDue(context.Background(), in); err != nil || got != want {
		t.Fatalf("sweep at %v with caps %d a day and %d in all released %d, %v; want %d", in.At, in.DailyCap, in.LifetimeCap, got, err, want)
	}
}

func TestPostgresSweepReleasesNothingAtALoweredLifetimeCap(t *testing.T) {
	r := store.NewPostgresReferralRepo(schemaPool(t))
	dueRewards(t, r, 4, t0)
	mustRelease(t, r, releaseIn(t0.Add(time.Hour), 3, 50), 3)

	nextDay := t0.Add(25 * time.Hour)
	mustRelease(t, r, releaseIn(nextDay, 5, 3), 0)
	mustRelease(t, r, releaseIn(nextDay, 5, 4), 1)
}

func TestPostgresDailyCapFollowsTheCalendarDayOfTheConfiguredZone(t *testing.T) {
	beforeMidnight := time.Date(2026, 11, 6, 16, 59, 0, 0, time.UTC)
	afterMidnight := beforeMidnight.Add(2 * time.Minute)
	hcm := releaseIn(t0, 1, 50).Location
	for _, tc := range []struct {
		zone      *time.Location
		afterward int
	}{{hcm, 1}, {time.UTC, 0}} {
		t.Run(tc.zone.String(), func(t *testing.T) {
			r := store.NewPostgresReferralRepo(schemaPool(t))
			dueRewards(t, r, 2, t0)
			mustRelease(t, r, store.ReleaseInput{At: beforeMidnight, DailyCap: 1, LifetimeCap: 50, Location: tc.zone}, 1)
			mustRelease(t, r, store.ReleaseInput{At: afterMidnight, DailyCap: 1, LifetimeCap: 50, Location: tc.zone}, tc.afterward)
		})
	}
}
