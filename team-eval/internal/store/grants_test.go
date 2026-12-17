package store_test

import (
	"context"
	"errors"
	"net/url"
	"os"
	"reflect"
	"sort"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	sdkconfig "github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/config"
	"github.com/buidangphuc/agora/platform-core/packages/go-sdk/pkg/testkit"

	"github.com/buidangphuc/team-eval/internal/app"
	"github.com/buidangphuc/team-eval/internal/config"
)

var baseTables = []string{
	"eval_trace_snapshots", "eval_batches", "eval_items", "eval_judge_scores",
	"eval_tasks", "eval_labels", "eval_writebacks", "eval_review_items",
	"eval_buyer_feedback", "eval_behaviour", "eval_ab_daily", "eval_l1_runs", "eval_labeler_weights",
}

var dashViews = []string{
	"ab_arm_metrics", "judge_human_agreement", "judge_pass_rate", "l1_pass_rate", "labeler_reliability",
}

var viewColumns = map[string][]string{
	"l1_pass_rate":          {"ts", "feature", "scenario", "passed", "total"},
	"judge_pass_rate":       {"ts", "judge", "criterion", "passed", "total"},
	"judge_human_agreement": {"ts", "judge", "fail_precision", "fail_recall", "n_traces"},
	"labeler_reliability":   {"ts", "labeler_pseudonym", "gold_accuracy", "self_consistency", "kappa", "n_labels", "weight"},
	"ab_arm_metrics":        {"arm", "day", "replies", "card_click_rate", "add_to_cart_rate", "error_rate", "p95_latency_ms", "token_cost"},
}

var dbSeq int

func withDB(t *testing.T, adminURL string) string {
	t.Helper()
	dbSeq++
	name := "evaltest_" + strings.ReplaceAll(strings.ToLower(t.Name()), "/", "_")
	name = strings.ReplaceAll(name, "-", "_")
	if len(name) > 40 {
		name = name[:40]
	}
	name += "_" + string(rune('a'+dbSeq))
	ctx := context.Background()
	c, err := pgx.Connect(ctx, adminURL)
	if err != nil {
		t.Fatalf("connect admin: %v", err)
	}
	defer c.Close(ctx)
	if _, err := c.Exec(ctx, "CREATE DATABASE "+name); err != nil {
		t.Fatalf("create database: %v", err)
	}
	u, _ := url.Parse(adminURL)
	u.Path = "/" + name
	return u.String()
}

func roleURL(t *testing.T, dbURL, user, password string) string {
	t.Helper()
	u, err := url.Parse(dbURL)
	if err != nil {
		t.Fatal(err)
	}
	u.User = url.UserPassword(user, password)
	return u.String()
}

func migrateWith(t *testing.T, dbURL string) {
	t.Helper()
	s := config.Settings{
		Runtime:  sdkconfig.Runtime{Env: "local", LogLevel: "error", LogJSON: true},
		GRPC:     sdkconfig.GRPC{Host: "127.0.0.1", Port: testkit.FreePort(t), ShutdownGrace: 5 * time.Second},
		Postgres: sdkconfig.Postgres{URL: dbURL},
	}
	if err := app.Migrate(context.Background(), s); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
}

func unsetROPassword(t *testing.T) {
	t.Helper()
	t.Setenv("EVAL_RO_PASSWORD", "")
	if err := os.Unsetenv("EVAL_RO_PASSWORD"); err != nil {
		t.Fatal(err)
	}
}

func migratedDB(t *testing.T) (admin, ro string) {
	t.Helper()
	unsetROPassword(t)
	adminURL := testkit.Postgres(t)
	db := withDB(t, adminURL)
	migrateWith(t, db)
	return db, roleURL(t, db, "eval_ro", "eval_ro_local")
}

func connect(t *testing.T, dsn string) *pgx.Conn {
	t.Helper()
	c, err := pgx.Connect(context.Background(), dsn)
	if err != nil {
		t.Fatalf("connect: %v", err)
	}
	t.Cleanup(func() { _ = c.Close(context.Background()) })
	return c
}

func requireDenied(t *testing.T, err error, what string) {
	t.Helper()
	var pe *pgconn.PgError
	if !errors.As(err, &pe) || pe.Code != "42501" {
		t.Errorf("%s: want permission denied (42501), got %v", what, err)
	}
}

func TestReadOnlyRoleGrants_EO07(t *testing.T) {
	_, ro := migratedDB(t)
	c := connect(t, ro)
	ctx := context.Background()
	for _, tbl := range []string{"eval_labels", "eval_items", "eval_tasks", "eval_review_items"} {
		_, err := c.Exec(ctx, "SELECT * FROM "+tbl)
		requireDenied(t, err, "SELECT "+tbl)
	}
	for _, v := range dashViews {
		rows, err := c.Query(ctx, "SELECT * FROM eval_dash."+v)
		if err != nil {
			t.Errorf("SELECT eval_dash.%s: %v", v, err)
			continue
		}
		rows.Close()
		if err := rows.Err(); err != nil {
			t.Errorf("SELECT eval_dash.%s: %v", v, err)
		}
	}
}

func TestReadOnlyRoleHasNoBaseTablePrivilege_EO07(t *testing.T) {
	adminDSN, _ := migratedDB(t)
	a := connect(t, adminDSN)
	ctx := context.Background()
	for _, tbl := range baseTables {
		var exists, sel bool
		if err := a.QueryRow(ctx, "SELECT to_regclass($1) IS NOT NULL", tbl).Scan(&exists); err != nil || !exists {
			t.Errorf("base table %s must exist: %v", tbl, err)
			continue
		}
		for _, priv := range []string{"SELECT", "INSERT", "UPDATE", "DELETE", "TRUNCATE"} {
			if err := a.QueryRow(ctx, "SELECT has_table_privilege('eval_ro', $1, $2)", tbl, priv).Scan(&sel); err != nil {
				t.Fatal(err)
			}
			if sel {
				t.Errorf("eval_ro must not hold %s on %s", priv, tbl)
			}
		}
	}
}

func TestServiceRoleCanUseBaseTables_EO20(t *testing.T) {
	adminDSN, _ := migratedDB(t)
	a := connect(t, adminDSN)
	ctx := context.Background()
	var exists bool
	if err := a.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='eval_svc')").Scan(&exists); err != nil || !exists {
		t.Fatalf("role eval_svc must exist: %v", err)
	}
	for _, tbl := range baseTables {
		for _, priv := range []string{"SELECT", "INSERT", "UPDATE", "DELETE"} {
			var ok bool
			if err := a.QueryRow(ctx, "SELECT has_table_privilege('eval_svc', $1, $2)", tbl, priv).Scan(&ok); err != nil {
				t.Fatalf("%s %s: %v", tbl, priv, err)
			}
			if !ok {
				t.Errorf("eval_svc must hold %s on %s", priv, tbl)
			}
		}
	}
}

func TestReadOnlyRoleCannotWrite_EO19(t *testing.T) {
	adminDSN, ro := migratedDB(t)
	c := connect(t, ro)
	a := connect(t, adminDSN)
	ctx := context.Background()
	stmts := []string{}
	for _, v := range dashViews {
		for _, priv := range []string{"INSERT", "UPDATE", "DELETE", "TRUNCATE"} {
			var held bool
			if err := a.QueryRow(ctx, "SELECT has_table_privilege('eval_ro', $1, $2)", "eval_dash."+v, priv).Scan(&held); err != nil {
				t.Fatal(err)
			}
			if held {
				t.Errorf("eval_ro must not hold %s on eval_dash.%s", priv, v)
			}
		}
		for _, s := range []string{
			"INSERT INTO eval_dash." + v + " DEFAULT VALUES",
			"UPDATE eval_dash." + v + " SET ts = NULL",
			"DELETE FROM eval_dash." + v,
		} {
			_, err := c.Exec(ctx, s)
			if err == nil {
				t.Errorf("%s: succeeded, want rejection", s)
			}
		}
	}
	for _, tbl := range baseTables {
		var col string
		if err := a.QueryRow(ctx, "SELECT column_name FROM information_schema.columns WHERE table_schema='public' AND table_name=$1 ORDER BY ordinal_position LIMIT 1", tbl).Scan(&col); err != nil {
			t.Fatalf("first column of %s: %v", tbl, err)
		}
		stmts = append(stmts,
			"INSERT INTO "+tbl+" DEFAULT VALUES",
			"UPDATE "+tbl+" SET "+col+" = "+col,
			"DELETE FROM "+tbl,
			"TRUNCATE "+tbl,
		)
	}
	stmts = append(stmts, "CREATE TABLE eval_ro_made_this (id int)", "CREATE TABLE eval_dash.eval_ro_made_this (id int)", "CREATE VIEW eval_dash.eval_ro_view AS SELECT 1")
	for _, s := range stmts {
		_, err := c.Exec(ctx, s)
		if err == nil {
			t.Errorf("%s: succeeded, want rejection", s)
			continue
		}
		requireDenied(t, err, s)
	}
	var made bool
	if err := a.QueryRow(ctx, "SELECT to_regclass('eval_ro_made_this') IS NOT NULL OR to_regclass('eval_dash.eval_ro_made_this') IS NOT NULL").Scan(&made); err != nil || made {
		t.Errorf("eval_ro created a table: %v %v", made, err)
	}
	var n int
	if err := a.QueryRow(ctx, "SELECT count(*) FROM eval_l1_runs").Scan(&n); err != nil || n != 0 {
		t.Errorf("rows changed: %d %v", n, err)
	}
}

func TestReadOnlyRoleHasNoOtherSchemaAccess_EO07(t *testing.T) {
	adminDSN, _ := migratedDB(t)
	a := connect(t, adminDSN)
	ctx := context.Background()
	var usage, create, dashUsage, dashCreate bool
	if err := a.QueryRow(ctx, `SELECT has_schema_privilege('eval_ro','eval_dash','USAGE'), has_schema_privilege('eval_ro','eval_dash','CREATE'),
		has_schema_privilege('eval_ro','public','CREATE'), false`).Scan(&dashUsage, &dashCreate, &create, &usage); err != nil {
		t.Fatal(err)
	}
	if !dashUsage || dashCreate || create {
		t.Errorf("eval_ro schema privileges: eval_dash USAGE=%v CREATE=%v, public CREATE=%v", dashUsage, dashCreate, create)
	}
}

func TestMigrationsCreateContract_EO20(t *testing.T) {
	adminDSN, _ := migratedDB(t)
	a := connect(t, adminDSN)
	ctx := context.Background()
	rows, err := a.Query(ctx, "SELECT c.relname FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='eval_dash' AND c.relkind IN ('r','v','m','f','p') ORDER BY 1")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for rows.Next() {
		var s string
		if err := rows.Scan(&s); err != nil {
			t.Fatal(err)
		}
		got = append(got, s)
	}
	rows.Close()
	want := append([]string(nil), dashViews...)
	sort.Strings(want)
	if !reflect.DeepEqual(got, want) {
		t.Errorf("eval_dash relations = %v, want exactly %v", got, want)
	}
	var kinds int
	if err := a.QueryRow(ctx, "SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid=c.relnamespace WHERE n.nspname='eval_dash' AND c.relkind='v'").Scan(&kinds); err != nil || kinds != 5 {
		t.Errorf("eval_dash views = %d, %v", kinds, err)
	}
	var role bool
	if err := a.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='eval_ro' AND rolcanlogin AND NOT rolsuper AND NOT rolcreatedb AND NOT rolcreaterole)").Scan(&role); err != nil || !role {
		t.Errorf("eval_ro must exist as plain login role: %v", err)
	}
	migrateWith(t, adminURLOnly(adminDSN))
	var v int
	if err := a.QueryRow(ctx, "SELECT version FROM schema_migrations").Scan(&v); err != nil || v < 2 {
		t.Errorf("schema_migrations version = %d, %v, want >= 2", v, err)
	}
}

func adminURLOnly(s string) string { return s }

func TestReadOnlyRolePassword_EO23(t *testing.T) {
	unsetROPassword(t)
	adminURL := testkit.Postgres(t)

	db1 := withDB(t, adminURL)
	migrateWith(t, db1)
	tryLogin := func(dsn string) error {
		c, err := pgx.Connect(context.Background(), dsn)
		if err == nil {
			_ = c.Close(context.Background())
		}
		return err
	}
	if err := tryLogin(roleURL(t, db1, "eval_ro", "eval_ro_local")); err != nil {
		t.Fatalf("eval_ro must log in with the default password: %v", err)
	}
	if err := tryLogin(roleURL(t, db1, "eval_ro", "wrong")); err == nil {
		t.Error("wrong password must be rejected")
	}

	t.Setenv("EVAL_RO_PASSWORD", "s3cret")
	db2 := withDB(t, adminURL)
	migrateWith(t, db2)
	c, err := pgx.Connect(context.Background(), roleURL(t, db2, "eval_ro", "s3cret"))
	if err != nil {
		t.Fatalf("eval_ro must log in with EVAL_RO_PASSWORD: %v", err)
	}
	_ = c.Close(context.Background())
	if err := tryLogin(roleURL(t, db2, "eval_ro", "eval_ro_local")); err == nil {
		t.Error("default password must be rejected once EVAL_RO_PASSWORD is set")
	}
	if err := tryLogin(roleURL(t, db2, "eval_ro", "wrong")); err == nil {
		t.Error("wrong password must be rejected")
	}
}

func TestViewColumnsExact_EO26_EO24(t *testing.T) {
	_, ro := migratedDB(t)
	c := connect(t, ro)
	ctx := context.Background()
	for view, want := range viewColumns {
		rows, err := c.Query(ctx, "SELECT column_name, data_type FROM information_schema.columns WHERE table_schema='eval_dash' AND table_name=$1 ORDER BY ordinal_position", view)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		types := map[string]string{}
		for rows.Next() {
			var n, ty string
			if err := rows.Scan(&n, &ty); err != nil {
				t.Fatal(err)
			}
			got = append(got, n)
			types[n] = ty
		}
		rows.Close()
		if !reflect.DeepEqual(got, want) {
			t.Errorf("%s columns = %v, want exactly %v", view, got, want)
		}
		if view != "ab_arm_metrics" && types["ts"] != "timestamp with time zone" {
			t.Errorf("%s.ts type = %q, want timestamptz", view, types["ts"])
		}
	}
}

func TestViewsHoldNoSensitiveColumns_EO21(t *testing.T) {
	_, ro := migratedDB(t)
	c := connect(t, ro)
	rows, err := c.Query(context.Background(), "SELECT table_name, column_name FROM information_schema.columns WHERE table_schema='eval_dash'")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	for rows.Next() {
		var tn, cn string
		if err := rows.Scan(&tn, &cn); err != nil {
			t.Fatal(err)
		}
		for _, bad := range []string{"critique", "edited_answer", "question", "answer", "trace_id", "request_id", "user_id", "username", "email"} {
			if cn == bad || strings.Contains(cn, bad) {
				t.Errorf("%s exposes forbidden column %s", tn, cn)
			}
		}
	}
}

func TestReliabilityViewDoesNotComputePseudonym_EO21(t *testing.T) {
	adminDSN, _ := migratedDB(t)
	a := connect(t, adminDSN)
	var def string
	if err := a.QueryRow(context.Background(), "SELECT pg_get_viewdef('eval_dash.labeler_reliability'::regclass)").Scan(&def); err != nil {
		t.Fatal(err)
	}
	low := strings.ToLower(def)
	for _, weak := range []string{"md5(", "sha1(", "sha256(", "digest(", "hmac(", "user_id", "identity"} {
		if strings.Contains(low, weak) {
			t.Errorf("labeler_reliability must expose the stored pseudonym, not derive or reference %q: %s", weak, def)
		}
	}
	var ty string
	if err := a.QueryRow(context.Background(), "SELECT data_type FROM information_schema.columns WHERE table_schema='eval_dash' AND table_name='labeler_reliability' AND column_name='labeler_pseudonym'").Scan(&ty); err != nil || ty != "text" {
		t.Errorf("labeler_pseudonym type = %q, %v, want text", ty, err)
	}
}
