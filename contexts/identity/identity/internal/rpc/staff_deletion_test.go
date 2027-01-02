package rpc_test

import (
	"context"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
	"google.golang.org/grpc/codes"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/config"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/identity"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/rpc"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"
	identityv1 "github.com/buidangphuc/agora/packages/go/gen/platform/identity/v1"
	"github.com/buidangphuc/agora/packages/go/pkg/auditx"
	"github.com/buidangphuc/agora/packages/go/pkg/auth"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

type workDeletionRepo struct{ *store.PostgresUserRepository }

func (workDeletionRepo) DeletionEraseAfter(context.Context, string) (time.Time, error) {
	return time.Time{}, nil
}

type workDeletionEnv struct {
	handler *rpc.PrivacyHandler
	pool    *pgxpool.Pool
	users   *store.PostgresUserRepository
	audit   *staffAudit
}

func newWorkDeletionEnv(t *testing.T) workDeletionEnv {
	t.Helper()
	pool, err := pgxpool.New(context.Background(), testkit.MigratedDB(t).App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	users := store.NewPostgresUserRepository(pool)
	audit := &staffAudit{}
	svc := identity.NewAccountDeletionService(identity.AccountDeletionDeps{
		Users: workDeletionRepo{users}, Obligations: &fakeObligations{}, Window: delWindow, SessionTTL: time.Hour, Gate: auditx.NewGate(audit, discardLogger()),
	})
	return workDeletionEnv{handler: rpc.NewPrivacyHandler(users, config.LegalTerms{}, config.PrivacyPolicy{}, config.SellerTerms{}, discardLogger()).WithAccountDeletion(svc), pool: pool, users: users, audit: audit}
}

func (e workDeletionEnv) account(t *testing.T, id string, roles ...string) context.Context {
	t.Helper()
	hash, err := bcrypt.GenerateFromPassword([]byte(delPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := e.users.Create(context.Background(), store.User{ID: id, Phone: storetest.Phone(id), PasswordHash: string(hash), Roles: roles}); err != nil {
		t.Fatal(err)
	}
	if _, err := store.NewPostgresSessionRepository(e.pool).CreateSession(context.Background(), store.Session{UserID: id}); err != nil {
		t.Fatal(err)
	}
	return auth.WithPrincipal(context.Background(), auth.Principal{ID: id, Type: auth.TypeUser})
}

func (e workDeletionEnv) count(t *testing.T, query string) int {
	t.Helper()
	var n int
	if err := e.pool.QueryRow(context.Background(), query).Scan(&n); err != nil {
		t.Fatal(err)
	}
	return n
}

func TestAWorkAccountCannotAskForItsDeletion(t *testing.T) {
	e := newWorkDeletionEnv(t)
	for _, ctx := range []context.Context{e.account(t, "member", "staff"), e.account(t, "owner", "admin")} {
		_, err := e.handler.RequestAccountDeletion(ctx, &identityv1.RequestAccountDeletionRequest{Password: delPassword})
		wantCode(t, err, codes.FailedPrecondition)
		wantCause(t, err, codes.FailedPrecondition, "WORK_ACCOUNT_NOT_DELETABLE", nil)
	}
	if pending := e.count(t, `SELECT count(*) FROM users WHERE erase_after IS NOT NULL`); pending != 0 {
		t.Errorf("pending = %d", pending)
	}
	if live := e.count(t, `SELECT count(*) FROM sessions WHERE NOT revoked`); live != 2 {
		t.Errorf("live sessions = %d, want 2", live)
	}
	if n := len(e.audit.recorded()); n != 0 {
		t.Errorf("audited %d refused calls", n)
	}
}

func TestAnOwnerCancelsAnOldRequest(t *testing.T) {
	e := newWorkDeletionEnv(t)
	ctx := e.account(t, "owner", "admin")
	if _, err := e.pool.Exec(context.Background(), `UPDATE users SET deletion_requested_at = now(), erase_after = now() + interval '1 day'`); err != nil {
		t.Fatal(err)
	}
	if _, err := e.handler.CancelAccountDeletion(ctx, &identityv1.CancelAccountDeletionRequest{}); err != nil {
		t.Fatal(err)
	}
	if pending := e.count(t, `SELECT count(*) FROM users WHERE erase_after IS NOT NULL`); pending != 0 {
		t.Errorf("pending = %d", pending)
	}
	ev := e.audit.recorded()
	if len(ev) != 1 || ev[0].Action != auditx.ActionAccountDeletionCancel || ev[0].TargetID != "owner" {
		t.Errorf("audit = %+v", ev)
	}
}
