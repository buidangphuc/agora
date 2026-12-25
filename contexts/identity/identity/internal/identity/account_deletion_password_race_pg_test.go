package identity_test

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/upstream"
)

type changedDuringObligations struct {
	noObligations
	change func()
}

func (o changedDuringObligations) UserObligations(ctx context.Context, id string) (upstream.UserObligations, error) {
	o.change()
	return o.noObligations.UserObligations(ctx, id)
}

type deletionUsers struct{ *store.PostgresUserRepository }

func (deletionUsers) DeletionEraseAfter(context.Context, string) (time.Time, error) {
	return time.Time{}, errors.New("not used by a request")
}

func TestDeletionRequestThatCheckedAReplacedPasswordIsRefused_Postgres(t *testing.T) {
	for name, alreadyPending := range map[string]bool{"nothing pending": false, "deletion already pending": true} {
		t.Run(name, func(t *testing.T) {
			ctx := context.Background()
			pool := identityPool(t)
			users, sessions := store.NewPostgresUserRepository(pool), store.NewPostgresSessionRepository(pool)
			owner := newSvc(t, users, sessions)
			registered, err := owner.Register(ctx, storetest.Phone("alice"), "old-password", "buyer")
			if err != nil {
				t.Fatalf("register: %v", err)
			}
			kept, _ := tokenPayload(t, registered.Token)["sid"].(string)
			stolen, err := owner.Login(ctx, storetest.Phone("alice"), "old-password")
			if err != nil {
				t.Fatalf("second session: %v", err)
			}
			other, _ := tokenPayload(t, stolen.Token)["sid"].(string)

			if alreadyPending {
				if _, err := pool.Exec(ctx, `UPDATE users SET deletion_requested_at = $2, erase_after = $2 WHERE id = $1`, registered.UserID, hoNow); err != nil {
					t.Fatal(err)
				}
			}
			svc := identity.NewAccountDeletionService(identity.AccountDeletionDeps{
				Users: deletionUsers{users}, Window: 48 * time.Hour, Now: func() time.Time { return hoNow },
				Obligations: changedDuringObligations{change: func() {
					if err := owner.ChangePassword(ctx, registered.UserID, kept, "old-password", "owner-password"); err != nil {
						t.Errorf("the owner's change: %v", err)
					}
				}},
			})
			if _, err := svc.Request(ctx, registered.UserID, other, "old-password"); !errors.Is(err, identity.ErrDeletionPasswordMismatch) {
				t.Errorf("request with the replaced password = %v, want ErrDeletionPasswordMismatch", err)
			}

			var pending, live bool
			if err := pool.QueryRow(ctx, `SELECT u.erase_after IS NOT NULL, NOT s.revoked
				FROM users u JOIN sessions s ON s.user_id = u.id WHERE s.id = $1`, kept).Scan(&pending, &live); err != nil {
				t.Fatal(err)
			}
			if pending != alreadyPending {
				t.Errorf("deletion pending = %t, want %t", pending, alreadyPending)
			}
			if !live {
				t.Error("the refused request revoked the owner's session")
			}
		})
	}
}
