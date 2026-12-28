package identity_test

import (
	"context"
	"errors"
	"testing"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

func TestSetUserStatusRefusesStaffAndOwners(t *testing.T) {
	e := newStaffEnv(t)
	ctx := context.Background()
	for _, role := range []string{"staff", "admin"} {
		u := e.account(t, "work-"+role, role, false)
		e.login(t, u)
		_, err := e.svc.SetUserStatus(ctx, "another-owner", u.ID, store.StatusBanned, "spam", "", nil)
		if !errors.Is(err, identity.ErrStatusPrecondition) {
			t.Errorf("%s: err = %v, want ErrStatusPrecondition", role, err)
		}
		got, err := e.users.GetByID(ctx, u.ID)
		if err != nil || got.Status != store.StatusActive {
			t.Errorf("%s: status = %q, %v", role, got.Status, err)
		}
		var live int
		if err := e.pool.QueryRow(ctx, `SELECT count(*) FROM sessions WHERE user_id = $1 AND NOT revoked`, u.ID).Scan(&live); err != nil || live != 1 {
			t.Errorf("%s: live sessions = %d, %v", role, live, err)
		}
	}
}
