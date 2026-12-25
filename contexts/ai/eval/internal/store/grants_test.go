package store_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"sort"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"

	"github.com/buidangphuc/agora/packages/go/pkg/migrate"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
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

func migratedDB(t *testing.T) (owner, ro string) {
	t.Helper()
	db := testkit.MigratedDB(t)
	return db.Owner, db.As("eval_ro", "eval_ro_local")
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
	ownerDSN, _ := migratedDB(t)
	a := connect(t, ownerDSN)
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
	ownerDSN, _ := migratedDB(t)
	a := connect(t, ownerDSN)
	ctx := context.Background()
	var exists bool
	if err := a.QueryRow(ctx, "SELECT EXISTS (SELECT 1 FROM pg_roles WHERE rolname='eval_app')").Scan(&exists); err != nil || !exists {
		t.Fatalf("role eval_app must exist: %v", err)
	}
	for _, tbl := range baseTables {
		for _, priv := range []string{"SELECT", "INSERT", "UPDATE", "DELETE"} {
			var ok bool
			if err := a.QueryRow(ctx, "SELECT has_table_privilege('eval_app', $1, $2)", tbl, priv).Scan(&ok); err != nil {
				t.Fatalf("%s %s: %v", tbl, priv, err)
			}
			if !ok {
				t.Errorf("eval_app must hold %s on %s", priv, tbl)
			}
		}
	}
}

func TestReadOnlyRoleCannotWrite_EO19(t *testing.T) {
	ownerDSN, ro := migratedDB(t)
	c := connect(t, ro)
	a := connect(t, ownerDSN)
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
	ownerDSN, _ := migratedDB(t)
	a := connect(t, ownerDSN)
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
	ownerDSN, _ := migratedDB(t)
	a := connect(t, ownerDSN)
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
	if err := migrate.Up(ctx, ownerDSN, os.DirFS(testkit.UnitMigrations(t))); err != nil {
		t.Fatalf("second run: %v", err)
	}
	var v int
	if err := a.QueryRow(ctx, "SELECT version FROM schema_migrations").Scan(&v); err != nil || v != 1 {
		t.Errorf("schema_migrations version = %d, %v, want 1", v, err)
	}
}

func TestMigrationFolder(t *testing.T) {
	testkit.CheckMigrations(t)
}

func TestDownMigrationsKeepTheBootstrapSchema(t *testing.T) {
	c := connect(t, testkit.MigratedDB(t).Owner)
	ctx := context.Background()
	apply := func(name string) {
		t.Helper()
		sql, err := os.ReadFile(filepath.Join(testkit.UnitMigrations(t), name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := c.Exec(ctx, string(sql)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
	}
	downs, err := filepath.Glob(filepath.Join(testkit.UnitMigrations(t), "*.down.sql"))
	if err != nil || len(downs) == 0 {
		t.Fatalf("down files = %d, %v", len(downs), err)
	}
	slices.Sort(downs)
	for _, down := range slices.Backward(downs) {
		apply(filepath.Base(down))
	}
	var schema bool
	var left int
	if err := c.QueryRow(ctx, `SELECT to_regnamespace('eval_dash') IS NOT NULL,
		(SELECT count(*) FROM pg_class c JOIN pg_namespace n ON n.oid = c.relnamespace
			WHERE n.nspname IN ('eval_dash', 'public') AND c.relkind IN ('r', 'p', 'v') AND c.relname <> 'schema_migrations')`).Scan(&schema, &left); err != nil {
		t.Fatal(err)
	}
	if !schema || left != 0 {
		t.Fatalf("after down: schema eval_dash exists = %v, relations left = %d, want true and 0", schema, left)
	}
	for _, down := range downs {
		apply(strings.Replace(filepath.Base(down), ".down.sql", ".up.sql", 1))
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
	ownerDSN, _ := migratedDB(t)
	a := connect(t, ownerDSN)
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
