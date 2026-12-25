package store_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func TestSetStatusBannedKillsRefreshTokensPG(t *testing.T) {
	ctx := t.Context()
	pool, sessions := refreshPG(t)
	banned := newPGSession(t, sessions, "u-rf1", "banned-1")
	newPGSession(t, sessions, "u-rf2", "other-1")
	rotate := func(presented, next string, at time.Time) store.RotateOutcome {
		t.Helper()
		res, err := sessions.RotateRefresh(ctx, presented, next, at, refreshGrace, refreshMaxAge, "", "", okEv("evt-"+next))
		if err != nil {
			t.Fatalf("RotateRefresh(%s): %v", presented, err)
		}
		return res.Outcome
	}
	for _, user := range []string{"banned", "other"} {
		if got := rotate(user+"-1", user+"-2", refreshT0); got != store.RotateRotated {
			t.Fatalf("rotation of %s before the ban = %v", user, got)
		}
	}

	var revoked []store.Session
	var changes []store.StatusChange
	if _, err := store.NewPostgresUserRepository(pool).SetStatus(ctx, "u-rf1", store.StatusBanned, "scam", time.Time{}, refreshT0,
		revokeBuilder(&revoked), statusBuilder(&changes)); err != nil {
		t.Fatalf("SetStatus: %v", err)
	}

	if row := pgRowOf(t, pool, banned.ID); !row.Revoked || row.RH != "" || row.PH != "" {
		t.Errorf("session of the banned user = %+v, want revoked without hashes", row)
	}
	soon := refreshT0.Add(time.Second)
	for _, token := range []string{"banned-2", "banned-1"} {
		if got := rotate(token, "next-"+token, soon); got != store.RotateStale {
			t.Errorf("rotation of %s after the ban = %v, want stale", token, got)
		}
	}
	if got := rotate("other-2", "other-3", soon); got != store.RotateRotated {
		t.Errorf("rotation of another user after the ban = %v, want rotated", got)
	}
}
