package store_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/growth/promotion/internal/store"
)

var hanoi = time.FixedZone("UTC+7", 7*60*60)

func TestXuExpireAtTheEndOfTheSameDayTwelveMonthsLater(t *testing.T) {
	for _, tc := range []struct{ name, earned, want string }{
		{"leap day", "2028-02-29T12:00:00+07:00", "2029-02-28T23:59:59+07:00"},
		{"day before a leap day", "2027-02-28T12:00:00+07:00", "2028-02-28T23:59:59+07:00"},
		{"last day of the year", "2026-12-31T08:00:00+07:00", "2027-12-31T23:59:59+07:00"},
		{"last minute of a Vietnam day", "2027-01-10T23:59:00+07:00", "2028-01-10T23:59:59+07:00"},
		{"first minute of a Vietnam day, still the day before in UTC", "2027-01-10T17:00:00Z", "2028-01-11T23:59:59+07:00"},
	} {
		earned, err := time.Parse(time.RFC3339, tc.earned)
		if err != nil {
			t.Fatal(err)
		}
		if got := store.XuExpiry(earned).In(hanoi).Format(time.RFC3339); got != tc.want {
			t.Errorf("%s: xu of %s expire at %s, want %s", tc.name, tc.earned, got, tc.want)
		}
	}
}
