package identity_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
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

func TestRefreshGraceReplayAfterKeyChangeReturnsAccessOnly(t *testing.T) {
	e := newRefreshEnv(t)
	r1 := e.first.RefreshToken
	origSid, _ := jwtClaims(t, e.first.Token)
	r2 := e.mustRefresh(t, r1).RefreshToken
	svc, err := identity.NewAuthService(e.users, e.sess, testSigner(t), time.Hour, []byte("another-refresh-token-hmac-secret-02"), newGate(nopAudit{}))
	if err != nil {
		t.Fatal(err)
	}
	e.svc = svc.WithClock(e.clock.Now)
	e.clock.Advance(5 * time.Second)
	res := e.mustRefresh(t, r1)
	if sid, _ := jwtClaims(t, res.Token); sid != origSid || res.RefreshToken != "" || !res.RefreshExpiresAt.IsZero() {
		t.Fatalf("a successor that is not the live token must not be returned, sid ok=%v empty=%v", sid == origSid, res.RefreshToken == "")
	}
	if next := e.mustRefresh(t, r2); next.RefreshToken == "" {
		t.Fatal("the live token must still rotate after a key change")
	}
	e.wantNotRevoked(t)
}
