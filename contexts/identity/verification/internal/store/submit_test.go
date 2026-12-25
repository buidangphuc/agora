package store_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/testkit"

	"github.com/buidangphuc/agora/contexts/identity/verification/internal/store"
)

type sqlTape struct {
	mu    sync.Mutex
	lines []string
	args  [][]any
}

func (s *sqlTape) TraceQueryStart(ctx context.Context, _ *pgx.Conn, d pgx.TraceQueryStartData) context.Context {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lines = append(s.lines, strings.Join(strings.Fields(d.SQL), " "))
	s.args = append(s.args, d.Args)
	return ctx
}

func (*sqlTape) TraceQueryEnd(context.Context, *pgx.Conn, pgx.TraceQueryEndData) {}

func (s *sqlTape) add(line string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.lines = append(s.lines, line)
	s.args = append(s.args, nil)
}

func tapedRepo(ctx context.Context, t *testing.T, pool *pgxpool.Pool) (*store.PostgresKycRepo, *sqlTape) {
	t.Helper()
	tape := &sqlTape{}
	cfg := pool.Config()
	cfg.ConnConfig.Tracer = tape
	taped, err := pgxpool.NewWithConfig(ctx, cfg)
	if err != nil {
		t.Fatalf("open taped pool: %v", err)
	}
	t.Cleanup(taped.Close)
	return store.NewPostgresKycRepo(taped), tape
}

func submission(id string) *store.Submission {
	return &store.Submission{ID: id, UserID: "u-1", DocType: "national_id", Status: store.StatusPending}
}

const (
	sqlLockGrants = "SELECT object_key, user_id, content_type, size_bytes, issued_at, expires_at, used_at FROM kyc_upload_grants WHERE object_key = ANY($1) ORDER BY object_key FOR UPDATE"
	sqlLockUser   = "SELECT pg_advisory_xact_lock(hashtext($1))"
	sqlInsertSub  = "INSERT INTO kyc_submissions (id, user_id, doc_type, doc_ref, status, created_at) VALUES ($1, $2, $3, $4, $5, clock_timestamp()) RETURNING created_at"
	sqlSupersede  = "UPDATE kyc_submissions SET superseded_at = $3 WHERE user_id = $1 AND id <> $2 AND superseded_at IS NULL"
	sqlInsertDoc  = "INSERT INTO kyc_documents (submission_id, doc_index, object_key, content_type, size_bytes, etag) VALUES ($1, $2, $3, $4, $5, $6)"
	sqlUseGrants  = "UPDATE kyc_upload_grants SET used_at = $2 WHERE object_key = ANY($1)"
)

func TestSubmitWithDocumentsStatementOrder(t *testing.T) {
	ctx := context.Background()
	pool := migratedPool(t)
	seed(ctx, t, store.NewPostgresKycRepo(pool), "u-1", "kyc/u-1/a", "kyc/u-1/b")
	repo, tape := tapedRepo(ctx, t, pool)

	in := submission("kyc_1")
	keys := []string{"kyc/u-1/b", "kyc/u-1/a"}
	var lockErr error
	got, err := repo.SubmitWithDocuments(ctx, in, keys, t0, func(gs []store.Grant) error {
		tape.add("verify " + gs[0].ObjectKey + " " + gs[1].ObjectKey)
		_, lockErr = pool.Exec(ctx, `SELECT 1 FROM kyc_upload_grants WHERE object_key = 'kyc/u-1/a' FOR UPDATE NOWAIT`)
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}

	want := []string{"begin", sqlLockGrants, "verify kyc/u-1/b kyc/u-1/a", sqlLockUser, sqlInsertSub, sqlSupersede, sqlInsertDoc, sqlInsertDoc, sqlUseGrants, "commit"}
	if !slices.Equal(tape.lines, want) {
		t.Fatalf("statements =\n%s\nwant\n%s", strings.Join(tape.lines, "\n"), strings.Join(want, "\n"))
	}
	if locked, ok := tape.args[1][0].([]string); !ok || !slices.Equal(locked, []string{"kyc/u-1/a", "kyc/u-1/b"}) {
		t.Errorf("lock keys = %v, want sorted order", tape.args[1][0])
	}
	var pgErr *pgconn.PgError
	if !errors.As(lockErr, &pgErr) || pgErr.Code != "55P03" {
		t.Errorf("second locker during verify: err = %v, want lock_not_available", lockErr)
	}
	if in.DocRef != "" || !in.CreatedAt.IsZero() || !slices.Equal(keys, []string{"kyc/u-1/b", "kyc/u-1/a"}) {
		t.Errorf("inputs changed: %+v %v", in, keys)
	}
	if got.DocRef != "kyc/u-1/b" || got.CreatedAt.IsZero() {
		t.Errorf("result = %+v, want doc_ref of the first requested key and created_at", got)
	}
	docs, err := repo.ListDocuments(ctx, "kyc_1")
	if err != nil || len(docs) != 2 || docs[0].ObjectKey != "kyc/u-1/b" || docs[1].ObjectKey != "kyc/u-1/a" {
		t.Errorf("documents = %+v, %v, want request order", docs, err)
	}
}

func TestSubmitWithDocumentsNilVerify(t *testing.T) {
	ctx := context.Background()
	repo := store.NewPostgresKycRepo(migratedPool(t))
	seed(ctx, t, repo, "u-1", "kyc/u-1/a")
	if _, err := repo.SubmitWithDocuments(ctx, submission("kyc_1"), []string{"kyc/u-1/a"}, t0, nil); err != nil {
		t.Fatal(err)
	}
}

func TestSubmitWithDocumentsRefusalPrecedence(t *testing.T) {
	ctx := context.Background()
	pool := migratedPool(t)
	plain := store.NewPostgresKycRepo(pool)
	seed(ctx, t, plain, "u-1", "kyc/u-1/a", "kyc/u-1/b")
	seed(ctx, t, plain, "u-2", "kyc/u-2/a")
	late := t0.Add(15 * time.Minute)

	for _, tc := range []struct {
		name string
		keys []string
		want error
		tape []string
	}{
		{"no keys", nil, store.ErrGrantInvalid, nil},
		{"duplicate key", []string{"kyc/u-1/a", "kyc/u-1/b", "kyc/u-1/a"}, store.ErrGrantInvalid, nil},
		{"expired before unknown", []string{"kyc/u-1/a", "kyc/u-1/none"}, store.ErrGrantInvalid, []string{"begin", sqlLockGrants, "rollback"}},
		{"expired before foreign", []string{"kyc/u-1/a", "kyc/u-2/a"}, store.ErrGrantInvalid, []string{"begin", sqlLockGrants, "rollback"}},
		{"expires exactly now", []string{"kyc/u-1/a", "kyc/u-1/b"}, store.ErrGrantExpired, []string{"begin", sqlLockGrants, "rollback"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			repo, tape := tapedRepo(ctx, t, pool)
			got, err := repo.SubmitWithDocuments(ctx, submission("kyc_1"), tc.keys, late, func([]store.Grant) error {
				t.Error("verify called")
				return nil
			})
			if !errors.Is(err, tc.want) || got != nil {
				t.Errorf("got = %+v, %v, want %v", got, err, tc.want)
			}
			if !slices.Equal(tape.lines, tc.tape) {
				t.Errorf("statements = %q, want %q", tape.lines, tc.tape)
			}
		})
	}
}

func TestSubmitWithDocumentsFailureAtEachStepStoresNothing(t *testing.T) {
	const raise = `CREATE FUNCTION fail_step() RETURNS trigger LANGUAGE plpgsql AS $$ BEGIN RAISE EXCEPTION 'step failed'; END $$;`
	full := []string{"begin", sqlLockGrants, sqlLockUser, sqlInsertSub, sqlSupersede, sqlInsertDoc, sqlInsertDoc, sqlUseGrants, "commit"}

	for _, tc := range []struct {
		name  string
		setup string
		code  string
		ran   int
	}{
		{"lock_grants", `ALTER TABLE kyc_upload_grants RENAME COLUMN size_bytes TO size_moved`, "42703", 2},
		{"insert_submission", raise + `CREATE TRIGGER f BEFORE INSERT ON kyc_submissions FOR EACH ROW EXECUTE FUNCTION fail_step()`, "P0001", 4},
		{"supersede_previous", raise + `CREATE TRIGGER f BEFORE UPDATE ON kyc_submissions FOR EACH ROW EXECUTE FUNCTION fail_step()`, "P0001", 5},
		{"insert_documents", raise + `CREATE TRIGGER f BEFORE INSERT ON kyc_documents FOR EACH ROW WHEN (NEW.doc_index = 1) EXECUTE FUNCTION fail_step()`, "P0001", 7},
		{"use_grants", raise + `CREATE TRIGGER f BEFORE UPDATE ON kyc_upload_grants FOR EACH ROW EXECUTE FUNCTION fail_step()`, "P0001", 8},
		{"commit", raise + `CREATE CONSTRAINT TRIGGER f AFTER INSERT ON kyc_documents DEFERRABLE INITIALLY DEFERRED FOR EACH ROW EXECUTE FUNCTION fail_step()`, "P0001", 9},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ctx := context.Background()
			db := testkit.MigratedDB(t)
			pool := openPool(t, db.App)
			plain := store.NewPostgresKycRepo(pool)
			seed(ctx, t, plain, "u-1", "kyc/u-1/a", "kyc/u-1/b")
			if _, err := plain.Create(ctx, pending("kyc_0", "u-1")); err != nil {
				t.Fatal(err)
			}
			if _, err := openPool(t, db.Owner).Exec(ctx, tc.setup); err != nil {
				t.Fatal(err)
			}
			repo, tape := tapedRepo(ctx, t, pool)

			got, err := repo.SubmitWithDocuments(ctx, submission("kyc_1"), []string{"kyc/u-1/a", "kyc/u-1/b"}, t0, okVerify)
			var pgErr *pgconn.PgError
			if !errors.As(err, &pgErr) || pgErr.Code != tc.code || got != nil {
				t.Fatalf("got = %+v, %v, want SQLSTATE %s", got, err, tc.code)
			}
			where := "kyc submit step " + tc.name + ": "
			if tc.name == "commit" {
				where = "commit kyc submit: "
			}
			if !strings.HasPrefix(err.Error(), where) {
				t.Errorf("err = %q, want prefix %q", err, where)
			}
			want := slices.Clone(full[:tc.ran])
			if tc.name != "commit" {
				want = append(want, "rollback")
			}
			if !slices.Equal(tape.lines, want) {
				t.Errorf("statements =\n%s\nwant\n%s", strings.Join(tape.lines, "\n"), strings.Join(want, "\n"))
			}
			var subs, superseded, docs, used int
			if err := pool.QueryRow(ctx, `SELECT (SELECT count(*) FROM kyc_submissions),
				(SELECT count(*) FROM kyc_submissions WHERE superseded_at IS NOT NULL),
				(SELECT count(*) FROM kyc_documents),
				(SELECT count(*) FROM kyc_upload_grants WHERE used_at IS NOT NULL)`).Scan(&subs, &superseded, &docs, &used); err != nil {
				t.Fatal(err)
			}
			if subs != 1 || superseded != 0 || docs != 0 || used != 0 {
				t.Errorf("submissions=%d superseded=%d documents=%d used=%d, want only the earlier submission", subs, superseded, docs, used)
			}
		})
	}
}
