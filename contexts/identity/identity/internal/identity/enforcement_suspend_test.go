package identity_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
)

func TestSetUserStatusSuspendPublishesSuspended(t *testing.T) {
	e := newEnfEnv(t)
	uid, admin := e.user("seller1", "seller"), e.admin("root")
	e.start()
	until := enfNow.Add(time.Hour)
	if _, err := e.svc.SetUserStatus(e.ctx, admin, uid, store.StatusSuspended, "spam", "", &until); err != nil {
		t.Fatalf("SetUserStatus: %v", err)
	}
	evs := e.statusEvents()
	if len(evs) != 1 {
		t.Fatalf("status events = %v, want one", evs)
	}
	ev := evs[0]
	if ev.GetUserId() != uid || ev.GetStatus() != identityv1.UserStatus_USER_STATUS_SUSPENDED ||
		ev.GetPreviousStatus() != identityv1.UserStatus_USER_STATUS_ACTIVE || ev.GetReasonCode() != "spam" {
		t.Errorf("event = %v, want active to suspended for spam", ev)
	}
	if ev.GetUntil() == nil || !ev.GetUntil().AsTime().Equal(until) {
		t.Errorf("until = %v, want %v", ev.GetUntil(), until)
	}
}
