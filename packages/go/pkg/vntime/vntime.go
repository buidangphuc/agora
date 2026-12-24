// Package vntime cuts moments into business days, which are calendar days in Vietnam.
package vntime

import "time"

// Offset is the distance of Vietnam time from UTC; Vietnam has no summer time.
const Offset = 7 * time.Hour

// Day returns the calendar date of t in Vietnam, as midnight UTC of that date.
func Day(t time.Time) time.Time {
	y, m, d := t.UTC().Add(Offset).Date()
	return time.Date(y, m, d, 0, 0, 0, 0, time.UTC)
}

// Monday returns the date of the Monday that starts the week of t in Vietnam, in the form of Day.
func Monday(t time.Time) time.Time {
	day := Day(t)
	return day.AddDate(0, 0, -((int(day.Weekday()) + 6) % 7))
}
