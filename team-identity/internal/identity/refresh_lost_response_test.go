package identity_test

import (
	"testing"
	"time"
)

func TestRefreshLostResponseReplayReturnsSameSuccessor(t *testing.T) {
	e := newRefreshEnv(t)
	r1 := e.first.RefreshToken
	lost := e.mustRefresh(t, r1)
	e.clock.Advance(5 * time.Second)
	replay := e.mustRefresh(t, r1)
	if replay.RefreshToken == "" || replay.RefreshToken != lost.RefreshToken {
		t.Fatalf("replay within the grace must return the lost successor token (empty=%v)", replay.RefreshToken == "")
	}
	if !replay.RefreshExpiresAt.Equal(lost.RefreshExpiresAt) {
		t.Fatalf("replay expiry = %v, want %v", replay.RefreshExpiresAt, lost.RefreshExpiresAt)
	}
	e.clock.Advance(time.Hour)
	if next := e.mustRefresh(t, replay.RefreshToken); next.RefreshToken == "" {
		t.Fatal("the replayed successor must rotate after the grace")
	}
	e.wantNotRevoked(t)
}
