package store_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/referral/internal/store"
)

func TestCapDayIsTheCalendarDayOfTheZone(t *testing.T) {
	zone := func(name string) *time.Location {
		loc, err := time.LoadLocation(name)
		if err != nil {
			t.Fatal(err)
		}
		return loc
	}
	newYork, hoChiMinh := zone("America/New_York"), zone("Asia/Ho_Chi_Minh")
	for name, tc := range map[string]struct {
		at         time.Time
		loc        *time.Location
		start, end string
	}{
		"23-hour day":         {time.Date(2026, 3, 8, 12, 0, 0, 0, newYork), newYork, "2026-03-08T05:00:00Z", "2026-03-09T04:00:00Z"},
		"25-hour day":         {time.Date(2026, 11, 1, 12, 0, 0, 0, newYork), newYork, "2026-11-01T04:00:00Z", "2026-11-02T05:00:00Z"},
		"first instant":       {time.Date(2026, 11, 6, 17, 0, 0, 0, time.UTC), hoChiMinh, "2026-11-06T17:00:00Z", "2026-11-07T17:00:00Z"},
		"last second":         {time.Date(2026, 11, 6, 16, 59, 59, 0, time.UTC), hoChiMinh, "2026-11-05T17:00:00Z", "2026-11-06T17:00:00Z"},
		"missing zone is UTC": {time.Date(2026, 11, 6, 23, 59, 59, 0, time.UTC), nil, "2026-11-06T00:00:00Z", "2026-11-07T00:00:00Z"},
	} {
		start, end := store.DayBounds(tc.at, tc.loc)
		if got := start.UTC().Format(time.RFC3339); got != tc.start {
			t.Errorf("%s: start = %s, want %s", name, got, tc.start)
		}
		if got := end.UTC().Format(time.RFC3339); got != tc.end {
			t.Errorf("%s: end = %s, want %s", name, got, tc.end)
		}
	}
}
