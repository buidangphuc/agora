package vntime_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/packages/go/pkg/vntime"
)

func at(t *testing.T, value string) time.Time {
	t.Helper()
	moment, err := time.Parse(time.RFC3339, value)
	if err != nil {
		t.Fatal(err)
	}
	return moment
}

func TestDayChangesAtMidnightInVietnam(t *testing.T) {
	for moment, want := range map[string]string{
		"2026-09-01T16:59:59Z":      "2026-09-01T00:00:00Z",
		"2026-09-01T17:00:00Z":      "2026-09-02T00:00:00Z",
		"2026-09-02T00:00:00Z":      "2026-09-02T00:00:00Z",
		"2026-09-01T09:59:59-07:00": "2026-09-01T00:00:00Z",
		"2026-09-02T00:00:00+07:00": "2026-09-02T00:00:00Z",
		"2026-12-31T17:00:00Z":      "2027-01-01T00:00:00Z",
	} {
		if got := vntime.Day(at(t, moment)); got != at(t, want).UTC() {
			t.Errorf("Day(%s) = %s, want %s", moment, got, want)
		}
	}
}

func TestMondayStartsTheWeekInVietnam(t *testing.T) {
	for moment, want := range map[string]string{
		"2026-08-09T16:59:59Z": "2026-08-03T00:00:00Z",
		"2026-08-09T17:00:00Z": "2026-08-10T00:00:00Z",
		"2026-08-10T12:00:00Z": "2026-08-10T00:00:00Z",
		"2026-08-12T00:00:00Z": "2026-08-10T00:00:00Z",
	} {
		if got := vntime.Monday(at(t, moment)); got != at(t, want).UTC() {
			t.Errorf("Monday(%s) = %s, want %s", moment, got, want)
		}
	}
}
