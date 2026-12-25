package identity_test

import (
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/events"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func TestSetUserStatusOnAnErasedUserIsRefusedWithoutAudit(t *testing.T) {
	for _, status := range []string{store.StatusActive, store.StatusRestricted, store.StatusSuspended, store.StatusBanned} {
		t.Run(status, func(t *testing.T) {
			e := newEnfEnv(t)
			admin, target := e.admin("root"), e.user("gone", "buyer")
			e.fixture(target, store.StatusDeleted, "", time.Time{})
			e.start()

			var until *time.Time
			if status == store.StatusSuspended {
				until = tp(enfNow.Add(time.Hour))
			}
			if _, err := e.svc.SetUserStatus(e.ctx, admin, target, status, "scam", "", until); !errors.Is(err, identity.ErrStatusPrecondition) {
				t.Errorf("err = %v, want ErrStatusPrecondition", err)
			}
			if n := e.audit.count(); n != 0 {
				t.Errorf("audit entries = %d, want 0", n)
			}
			if n := len(e.rows(events.UserStatusChangedEventType)); n != 0 {
				t.Errorf("UserStatusChanged events = %d, want 0", n)
			}
			if got := e.stored(target).Status; got != store.StatusDeleted {
				t.Errorf("status = %q, want deleted", got)
			}
		})
	}
}

func TestSetUserStatusOfAUserErasedDuringTheAuditIsRefused(t *testing.T) {
	e := newEnfEnv(t)
	admin, target := e.admin("root"), e.user("going", "buyer")
	e.start()
	e.audit.onHit = func() { e.fixture(target, store.StatusDeleted, "", time.Time{}) }

	if _, err := e.svc.SetUserStatus(e.ctx, admin, target, store.StatusActive, "appeal_accepted", "", nil); !errors.Is(err, identity.ErrStatusPrecondition) {
		t.Errorf("err = %v, want ErrStatusPrecondition", err)
	}
	if got := e.stored(target).Status; got != store.StatusDeleted {
		t.Errorf("status = %q, want deleted", got)
	}
	if n := len(e.rows(events.UserStatusChangedEventType)); n != 0 {
		t.Errorf("UserStatusChanged events = %d, want 0", n)
	}
}
