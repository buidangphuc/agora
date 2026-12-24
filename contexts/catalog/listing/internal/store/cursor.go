package store

import (
	"strings"
	"time"
)

// EncodeTimeCursor returns the keyset cursor of a row ordered by a time and its id.
func EncodeTimeCursor(at time.Time, id string) string {
	return at.UTC().Format(time.RFC3339Nano) + "|" + id
}

// ParseTimeCursor reverses EncodeTimeCursor; ErrInvalidCursor for any other text.
func ParseTimeCursor(c string) (time.Time, string, error) {
	ts, id, ok := strings.Cut(c, "|")
	if !ok || id == "" {
		return time.Time{}, "", ErrInvalidCursor
	}
	at, err := time.Parse(time.RFC3339Nano, ts)
	if err != nil {
		return time.Time{}, "", ErrInvalidCursor
	}
	return at, id, nil
}
