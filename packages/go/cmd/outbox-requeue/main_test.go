package main

import (
	"bytes"
	"context"
	"encoding/json"
	"maps"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/packages/go/pkg/config"
	"github.com/buidangphuc/agora/packages/go/pkg/outbox"
	"github.com/buidangphuc/agora/packages/go/pkg/postgres"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

const table = "shop_outbox_events"

type output struct {
	Table    string `json:"table"`
	Applied  bool   `json:"applied"`
	Matched  int64  `json:"matched"`
	Requeued int64  `json:"requeued"`
	Rows     []struct {
		EventID   string `json:"event_id"`
		Topic     string `json:"topic"`
		EventType string `json:"event_type"`
		Attempts  int    `json:"attempts"`
		Error     string `json:"error"`
		CreatedAt string `json:"created_at"`
	} `json:"rows"`
}

func seeded(t *testing.T) *pgxpool.Pool {
	t.Helper()
	ctx := context.Background()
	dsn := testkit.Schema(t, testkit.SharedPostgres(t))
	t.Setenv("DATABASE_URL", dsn)
	pool, err := postgres.Open(ctx, config.Postgres{URL: dsn, MaxConns: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	ddl, err := outbox.SchemaSQL(table)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, ddl); err != nil {
		t.Fatal(err)
	}
	for _, r := range [][4]string{
		{"p1", "orders", "failed", "kafka: message too large"},
		{"p2", "orders", "failed", "kafka: corrupt message"},
		{"p3", "", "failed", "kafka: message too large"},
		{"done", "orders", "published", "kafka: message too large"},
		{"wait", "orders", "pending", "kafka: message too large"},
	} {
		if _, err := pool.Exec(ctx, `INSERT INTO `+table+`
			(event_id, aggregate_type, aggregate_id, event_type, payload, topic, status, attempts, error)
			VALUES ($1, 'Agg', 'person-' || $1, 'T', 'secret-body', NULLIF($2, ''), $3, 3, $4)`, r[0], r[1], r[2], r[3]); err != nil {
			t.Fatal(err)
		}
	}
	return pool
}

func states(t *testing.T, pool *pgxpool.Pool) map[string]string {
	t.Helper()
	rows, err := pool.Query(context.Background(), `SELECT event_id, status || ':' || attempts || ':' || COALESCE(error, '') FROM `+table)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	out := map[string]string{}
	for rows.Next() {
		var id, st string
		if err := rows.Scan(&id, &st); err != nil {
			t.Fatal(err)
		}
		out[id] = st
	}
	if err := rows.Err(); err != nil {
		t.Fatal(err)
	}
	return out
}

func call(t *testing.T, args ...string) (output, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if code := run(append([]string{"-table", table}, args...), &stdout, &stderr); code != 0 {
		t.Fatalf("run(%v) = %d: %s", args, code, stderr.String())
	}
	var out output
	if err := json.Unmarshal(stdout.Bytes(), &out); err != nil {
		t.Fatalf("output %q: %v", stdout.String(), err)
	}
	return out, stdout.String()
}

func ids(o output) []string {
	got := []string{}
	for _, r := range o.Rows {
		got = append(got, r.EventID)
	}
	return got
}

func TestDryRunShowsTheRowsAndChangesNothing(t *testing.T) {
	pool := seeded(t)
	before := states(t, pool)
	out, raw := call(t, "-error-contains", "too large")
	if out.Table != table || out.Applied || out.Matched != 2 || out.Requeued != 0 || !slices.Equal(ids(out), []string{"p1", "p3"}) {
		t.Fatalf("output = %s", raw)
	}
	if r := out.Rows[0]; r.Topic != "orders" || r.EventType != "T" || r.Attempts != 3 || r.Error != "kafka: message too large" || r.CreatedAt == "" {
		t.Fatalf("row = %+v", r)
	}
	if out, raw := call(t, "-all", "-limit", "1"); out.Matched != 3 || !slices.Equal(ids(out), []string{"p1"}) {
		t.Fatalf("limited output = %s", raw)
	}
	if out, raw := call(t, "-event-id", "done"); out.Matched != 0 || !strings.Contains(raw, `"rows":[]`) {
		t.Fatalf("published row: output = %s", raw)
	}
	if after := states(t, pool); !maps.Equal(before, after) {
		t.Fatalf("rows changed from %v to %v", before, after)
	}
}

func TestApplyRequeuesOnlyTheMatchingParkedRows(t *testing.T) {
	for name, tc := range map[string]struct {
		args []string
		want []string
	}{
		"event id":           {[]string{"-event-id", "p2"}, []string{"p2"}},
		"topic":              {[]string{"-topic", "orders"}, []string{"p1", "p2"}},
		"error":              {[]string{"-error-contains", "too large"}, []string{"p1", "p3"}},
		"all":                {[]string{"-all"}, []string{"p1", "p2", "p3"}},
		"more than shown":    {[]string{"-all", "-limit", "1"}, []string{"p1", "p2", "p3"}},
		"a row backing off":  {[]string{"-event-id", "wait"}, nil},
		"a published row":    {[]string{"-event-id", "done"}, nil},
		"an unknown row":     {[]string{"-event-id", "nope"}, nil},
		"an unmatched topic": {[]string{"-topic", "billing"}, nil},
	} {
		t.Run(name, func(t *testing.T) {
			pool := seeded(t)
			want := states(t, pool)
			for _, id := range tc.want {
				want[id] = "pending:0:"
			}
			out, raw := call(t, append(tc.args, "-apply")...)
			if !out.Applied || out.Matched != int64(len(tc.want)) || out.Requeued != int64(len(tc.want)) {
				t.Fatalf("output = %s", raw)
			}
			if got := states(t, pool); !maps.Equal(got, want) {
				t.Fatalf("rows = %v, want %v", got, want)
			}
		})
	}
}

func TestOutputHoldsNoPayloadAndNoAggregateID(t *testing.T) {
	seeded(t)
	_, raw := call(t, "-all", "-apply")
	for _, private := range []string{"secret-body", "person-", "payload", "aggregate"} {
		if strings.Contains(raw, private) {
			t.Errorf("output holds %q: %s", private, raw)
		}
	}
}

func TestBadFlagsExitWith2(t *testing.T) {
	t.Setenv("DATABASE_URL", "")
	for name, args := range map[string][]string{
		"no table":       {"-all"},
		"no selector":    {"-table", table},
		"empty selector": {"-table", table, "-topic", ""},
		"two selectors":  {"-table", table, "-topic", "orders", "-all"},
		"empty and all":  {"-table", table, "-topic", "", "-all"},
		"zero limit":     {"-table", table, "-all", "-limit", "0"},
		"argument":       {"-table", table, "-all", "extra"},
		"unknown flag":   {"-table", table, "-force"},
	} {
		t.Run(name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			if code := run(args, &stdout, &stderr); code != 2 || stdout.Len() != 0 || stderr.Len() == 0 {
				t.Fatalf("exit %d, stdout %q, stderr %q", code, stdout.String(), stderr.String())
			}
		})
	}
}

func TestDatabaseErrorsExitWith1(t *testing.T) {
	var stdout, stderr bytes.Buffer
	t.Setenv("DATABASE_URL", "")
	if code := run([]string{"-table", table, "-all"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "DATABASE_URL") {
		t.Fatalf("no database: exit %d, stderr %q", code, stderr.String())
	}
	seeded(t)
	stderr.Reset()
	if code := run([]string{"-table", "missing_table", "-all"}, &stdout, &stderr); code != 1 || !strings.Contains(stderr.String(), "missing_table") {
		t.Fatalf("no table: exit %d, stderr %q", code, stderr.String())
	}
	if stdout.Len() != 0 {
		t.Fatalf("stdout = %q", stdout.String())
	}
}
