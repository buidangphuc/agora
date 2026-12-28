package identity_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/packages/go/pkg/staffperm"
)

func TestAMemberCannotSetTheStatusOfStaff(t *testing.T) {
	e := newStaffEnv(t)
	ctx := context.Background()
	actor := e.account(t, "user-team", "staff", false)
	e.group(t, actor.ID, staffperm.UserView, staffperm.UserSetStatus)
	for _, target := range []store.User{
		e.account(t, "other-member", "staff", false),
		e.account(t, "owner", "admin", false),
		actor,
	} {
		e.login(t, target)
		_, err := e.svc.SetUserStatus(ctx, actor.ID, target.ID, store.StatusBanned, "spam", "", nil)
		if !errors.Is(err, identity.ErrStatusPrecondition) {
			t.Errorf("%s: err = %v, want ErrStatusPrecondition", target.DisplayName, err)
		}
		got, err := e.users.GetByID(ctx, target.ID)
		if err != nil || got.Status != store.StatusActive {
			t.Errorf("%s: status = %q, %v", target.DisplayName, got.Status, err)
		}
		var live int
		if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM sessions WHERE user_id = $1 AND NOT revoked`, target.ID).Scan(&live); err != nil || live != 1 {
			t.Errorf("%s: live sessions = %d, %v", target.DisplayName, live, err)
		}
	}
}
