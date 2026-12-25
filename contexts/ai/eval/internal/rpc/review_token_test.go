package rpc

import (
	"testing"
	"time"

	"github.com/google/uuid"
	"pgregory.net/rapid"
)

func TestAReviewTokenKeepsItsInstantAndId(t *testing.T) {
	first := time.Date(2000, 1, 1, 0, 0, 0, 0, time.UTC).UnixMicro()
	last := time.Date(2100, 1, 1, 0, 0, 0, 0, time.UTC).UnixMicro()
	rapid.Check(t, func(rt *rapid.T) {
		zone := time.FixedZone("", 60*rapid.IntRange(-12*60, 14*60).Draw(rt, "offset"))
		at := time.UnixMicro(rapid.Int64Range(first, last).Draw(rt, "micros")).In(zone)
		id := uuid.UUID(rapid.SliceOfN(rapid.Byte(), 16, 16).Draw(rt, "id")).String()
		gotAt, gotID, err := decodeToken(encodeToken(at, id))
		if err != nil || !gotAt.Equal(at) || gotID != id {
			rt.Fatalf("token of %v, %s reads as %v, %s, %v", at, id, gotAt, gotID, err)
		}
	})
}
