package store_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store/storetest"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/identity/identity/internal/store"
)

type sqlTape struct {
	mu    sync.Mutex
	lines []string
}

func (s *sqlTape) add(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lines = append(s.lines, line)
}

func (s *sqlTape) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	words := strings.Fields(d.SQL)
	switch {
	case strings.HasSuffix(d.SQL, "FOR UPDATE"):
		s.add("lock " + words[3])
	case words[0] == "INSERT":
		s.add("insert " + words[2] + " " + d.Args[0].(string))
	case words[0] == "UPDATE":
		s.add("update " + words[1])
	default:
		s.add(d.SQL)
	}
	return ctx
}

func (*sqlTape) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

type setStatusEnv struct {
	pool *pgxpool.Pool
	repo *store.PostgresUserRepository
	tape *sqlTape
}

func newSetStatusEnv(t *testing.T, setup string) setStatusEnv {
	t.Helper()
	ctx := context.Background()
	pool, owner := latestPools(t)
	if _, err := store.NewPostgresUserRepository(pool).Create(ctx, store.User{ID: "ue-st", Phone: storetest.Phone("ue-st"), PasswordHash: "x", Roles: []string{"buyer"}}); err != nil {
		t.Fatal(err)
	}
	sessions := store.NewPostgresSessionRepository(pool)
	for _, s := range []store.Session{
		{ID: "s-late", CreatedAt: enfNow.Add(time.Minute)},
		{ID: "s-b", CreatedAt: enfNow},
		{ID: "s-a", CreatedAt: enfNow},
	} {
		s.UserID, s.RefreshHash, s.RefreshExpiresAt = "ue-st", "h-"+s.ID, enfNow.Add(time.Hour)
		if _, err := sessions.CreateSession(ctx, s); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := owner.Exec(ctx, setup); err != nil {
		t.Fatal(err)
	}
	tape := &sqlTape{}
	cfg := pool.Config()
	cfg.ConnConfig.Tracer = tape
	taped, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(taped.Close)
	return setStatusEnv{pool: pool, repo: store.NewPostgresUserRepository(taped), tape: tape}
}

func (e setStatusEnv) set(status, failOn string) (store.StatusResult, error) {
	boom := errors.New("boom")
	return e.repo.SetStatus(context.Background(), "ue-st", status, "scam", time.Time{}, enfNow,
		func(s store.Session) (store.OutboxRow, error) {
			e.tape.add("build revoke " + s.ID)
			if failOn == s.ID {
				return store.OutboxRow{}, boom
			}
			return store.OutboxRow{EventID: "rev-" + s.ID, AggregateID: s.UserID, EventType: evRevoked, Payload: []byte("x")}, nil
		},
		func(c store.StatusChange) (store.OutboxRow, error) {
			e.tape.add("build status " + c.PreviousStatus + ">" + c.Status)
			if failOn == "status" {
				return store.OutboxRow{}, boom
			}
			return store.OutboxRow{EventID: "status", AggregateID: c.UserID, EventType: evStatus, Payload: []byte("x")}, nil
		})
}

var bannedTape = []string{
	"begin", "lock users", "update sessions",
	"build revoke s-a", "insert identity_outbox_events rev-s-a",
	"build revoke s-b", "insert identity_outbox_events rev-s-b",
	"build revoke s-late", "insert identity_outbox_events rev-s-late",
	"update users", "build status active>banned", "insert identity_outbox_events status", "commit",
}

func TestSetStatusStatementOrderPG(t *testing.T) {
	for _, tc := range []struct {
		status  string
		revoked int
		tape    []string
	}{
		{store.StatusBanned, 3, bannedTape},
		{store.StatusActive, 0, []string{"begin", "lock users", "update users", "build status active>active", "insert identity_outbox_events status", "commit"}},
	} {
		t.Run(tc.status, func(t *testing.T) {
			e := newSetStatusEnv(t, "")
			res, err := e.set(tc.status, "")
			if err != nil {
				t.Fatal(err)
			}
			if res.SessionsRevoked != tc.revoked || res.User.ID != "ue-st" || res.User.Status != tc.status {
				t.Errorf("result = %+v, want %d revoked and status %s", res, tc.revoked, tc.status)
			}
			if !slices.Equal(e.tape.lines, tc.tape) {
				t.Errorf("calls =\n%s\nwant\n%s", strings.Join(e.tape.lines, "\n"), strings.Join(tc.tape, "\n"))
			}
		})
	}
}

func TestSetStatusFailureAtEachStepPG(t *testing.T) {
	const raise = `CREATE FUNCTION fail_step() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'step failed'; END $$;`
	const raised = "ERROR: step failed (SQLSTATE P0001)"
	for _, tc := range []struct {
		name   string
		setup  string
		failOn string
		want   string
		ran    int
	}{
		{"lock user", `ALTER TABLE users RENAME COLUMN status TO status_moved`, "", `lock user "ue-st": ERROR: column "status" does not exist (SQLSTATE 42703)`, 2},
		{"revoke sessions", raise + `CREATE TRIGGER f BEFORE UPDATE ON sessions FOR EACH ROW EXECUTE FUNCTION fail_step()`, "", "revoke sessions: " + raised, 3},
		{"build revoke event", "", "s-b", "build revoke event: boom", 6},
		{"enqueue revoke event", raise + `CREATE TRIGGER f BEFORE INSERT ON identity_outbox_events FOR EACH ROW WHEN (NEW.event_id = 'rev-s-b') EXECUTE FUNCTION fail_step()`, "", `enqueue outbox event "rev-s-b": ` + raised, 7},
		{"update user", raise + `CREATE TRIGGER f BEFORE UPDATE ON users FOR EACH ROW EXECUTE FUNCTION fail_step()`, "", "update user status: " + raised, 10},
		{"build status event", "", "status", "build status event: boom", 11},
		{"enqueue status event", raise + `CREATE TRIGGER f BEFORE INSERT ON identity_outbox_events FOR EACH ROW WHEN (NEW.event_id = 'status') EXECUTE FUNCTION fail_step()`, "", `enqueue outbox event "status": ` + raised, 12},
		{"commit", raise + `CREATE CONSTRAINT TRIGGER f AFTER UPDATE ON users DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION fail_step()`, "", "commit tx: " + raised, 13},
	} {
		t.Run(tc.name, func(t *testing.T) {
			e := newSetStatusEnv(t, tc.setup)
			res, err := e.set(store.StatusBanned, tc.failOn)
			if err == nil || err.Error() != tc.want {
				t.Fatalf("err = %v, want %s", err, tc.want)
			}
			if res.SessionsRevoked != 0 || res.User.ID != "" {
				t.Errorf("result = %+v, want empty", res)
			}
			want := slices.Clone(bannedTape[:tc.ran])
			if tc.name != "commit" {
				want = append(want, "rollback")
			}
			if !slices.Equal(e.tape.lines, want) {
				t.Errorf("calls =\n%s\nwant\n%s", strings.Join(e.tape.lines, "\n"), strings.Join(want, "\n"))
			}
			var changed, revoked, events int
			if err := e.pool.QueryRow(context.Background(), `SELECT (SELECT count(*) FROM users WHERE status_changed_at IS NOT NULL),
				(SELECT count(*) FROM sessions WHERE revoked), (SELECT count(*) FROM identity_outbox_events)`).Scan(&changed, &revoked, &events); err != nil {
				t.Fatal(err)
			}
			if changed != 0 || revoked != 0 || events != 0 {
				t.Errorf("users changed=%d sessions revoked=%d events=%d, want 0", changed, revoked, events)
			}
		})
	}
}
