package rpc_test

import (
	"bytes"
	"context"
	"errors"
	"log/slog"
	"slices"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/rpc"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/sqltape"
)

const getTrace = "langfuse trace"

var (
	loadCalls = []string{
		"SELECT trace_id, tags, user_hmac FROM eval_trace_snapshots W",
	}
	goldCalls = []string{
		"SELECT trace_id, lower(gold_verdict) FROM eval_trace_snapsho",
		"SELECT t.labeler_id, t.kind, t.item_id::text, l.verdict, i.e",
		"SELECT l.item_id::text, l.labeler_id, l.mode, l.criterion, l",
		"SELECT item_id::text, trace_id, question, answer, cards, con",
	}
	fetchCalls  = []string{getTrace, getTrace, getTrace, getTrace}
	doubleCalls = []string{getTrace, getTrace}
	storeCalls  = []string{
		"begin",
		"SELECT pg_advisory_xact_lock_shared(hashtextextended($1, 0))",
		"SELECT EXISTS (SELECT 1 FROM eval_erased_users WHERE user_hm",
		"INSERT INTO eval_batches (size, criterion, audience, feature",
		"batch of 7",
		"commit",
	}
)

func seedConsensusGold(t *testing.T, pool *pgxpool.Pool, traceID string) {
	t.Helper()
	ctx := context.Background()
	var batch, item string
	if err := pool.QueryRow(ctx, `INSERT INTO eval_batches (size, criterion, audience) VALUES (1, 'relevance', 'synthetic') RETURNING batch_id::text`).Scan(&batch); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `INSERT INTO eval_items (batch_id, trace_id, question, answer, synthetic) VALUES ($1, $2, 'consensus q', 'consensus a', true) RETURNING item_id::text`, batch, traceID).Scan(&item); err != nil {
		t.Fatal(err)
	}
	for _, l := range []string{"lab-1", "lab-2"} {
		if _, err := pool.Exec(ctx, `INSERT INTO eval_labels (item_id, labeler_id, trace_id, criterion, verdict, source) VALUES ($1, $2, $3, 'relevance', 'fail', 'batch')`, item, l, traceID); err != nil {
			t.Fatal(err)
		}
	}
}

func statusIs(err error, c codes.Code, msg string) bool {
	return status.Code(err) == c && status.Convert(err).Message() == msg
}

func captureLogs(t *testing.T) *bytes.Buffer {
	t.Helper()
	var buf bytes.Buffer
	previous := slog.Default()
	slog.SetDefault(slog.New(slog.NewTextHandler(&buf, nil)))
	t.Cleanup(func() { slog.SetDefault(previous) })
	return &buf
}

func TestCreateBatchCallSequence(t *testing.T) {
	seeds := append(synth("price", "one_match", 6), realSeeds("price", 1)...)
	seeds = append(seeds, seed{id: "s-hand", feature: "stock", scenario: "one_match", synthetic: true, user: "hand-owner"})
	_, base, lf := env(t, seeds...)
	if _, err := base.Exec(context.Background(), `UPDATE eval_trace_snapshots SET gold_verdict = 'pass', gold_criterion = 'relevance' WHERE trace_id = 's-hand'`); err != nil {
		t.Fatal(err)
	}
	seedConsensusGold(t, base, "s-consensus")
	pool, tape := sqltape.Pool(t, base)
	svc := rpc.NewAdminService(rpc.AdminDeps{Pool: pool, Langfuse: lf})

	var fetched, failFetch atomic.Int64
	lf.setOnGet(func(string) {
		tape.Note(getTrace)
		if fetched.Add(1) == failFetch.Load() {
			lf.setFail(errors.New("connection refused"))
		}
	})
	reset := func(failSQL int, failGet int64) {
		tape.Reset(failSQL)
		lf.setFail(nil)
		fetched.Store(0)
		failFetch.Store(failGet)
	}
	r := req(4, evalv1.Audience_AUDIENCE_BOTH, "price")
	r.GoldRatio, r.DoubleRatio = 0.5, 0.5
	logs := captureLogs(t)
	expectFailure := func(what, step string, c codes.Code, msg string, want []string) {
		t.Helper()
		logs.Reset()
		if resp, err := svc.CreateBatch(asAdmin(), r); resp != nil || !statusIs(err, c, msg) {
			t.Errorf("%s: got %v, %v, want %v %q", what, resp, err, c, msg)
		}
		if got := logs.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, "step="+step+" error=") {
			t.Errorf("%s: log = %q, want one line with the cause and step %s", what, got, step)
		}
		if got := logs.String(); strings.Contains(got, "admin-1") || strings.Contains(got, "hmac-") {
			t.Errorf("%s: log identifies a user: %q", what, got)
		}
		if got := tape.Calls(); !slices.Equal(got, want) {
			t.Errorf("%s: calls =\n%s\nwant\n%s", what, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if n := count(t, base, `SELECT count(*) FROM eval_batches WHERE created_by = 'admin-1'`); n != 0 {
			t.Fatalf("%s: %d batches stored, want 0", what, n)
		}
	}

	reset(1, 0)
	expectFailure("snapshots", "draw_sample", codes.Internal, "read snapshots", loadCalls)
	for i, statement := range goldCalls {
		reset(i+2, 0)
		expectFailure(statement, "pick_gold", codes.Internal, "read gold pool", slices.Concat(loadCalls, goldCalls[:i+1]))
	}
	reset(0, 1)
	expectFailure("fetch", "fetch_text", codes.Unavailable, "langfuse unavailable", slices.Concat(loadCalls, goldCalls, fetchCalls))
	reset(0, int64(len(fetchCalls)+1))
	expectFailure("fetch doubles", "add_doubles", codes.Unavailable, "langfuse unavailable", slices.Concat(loadCalls, goldCalls, fetchCalls, doubleCalls))
	beforeStore := slices.Concat(loadCalls, goldCalls, fetchCalls, doubleCalls)
	for i, statement := range storeCalls {
		reset(1+len(goldCalls)+i+1, 0)
		want := slices.Concat(beforeStore, storeCalls[:i+1])
		if statement != "begin" && statement != "commit" {
			want = append(want, "rollback")
		}
		expectFailure(statement, "store_batch", codes.Internal, "store batch", want)
	}

	reset(0, 0)
	create(t, svc, r)
	if got, want := tape.Calls(), slices.Concat(beforeStore, storeCalls); !slices.Equal(got, want) {
		t.Errorf("calls =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
	items := tape.BatchArgs()
	if len(items) != 7 {
		t.Fatalf("items = %d, want 3 ordinary, 2 gold and 2 doubles", len(items))
	}
	seen := map[string]bool{}
	for i, kind := range []string{"ordinary", "ordinary", "ordinary", "gold", "gold", "double", "double"} {
		trace, _ := items[i][1].(string)
		question, synthetic, expected := "question "+trace, trace != "r-price-0", any(nil)
		switch trace {
		case "s-hand":
			expected = "pass"
		case "s-consensus":
			question, expected = "consensus q", "fail"
		}
		if (i == 3) != (trace == "s-hand") || (i == 4) != (trace == "s-consensus") || seen[trace] {
			t.Errorf("item %d holds trace %q, want hand gold, then consensus gold, and no trace twice", i, trace)
		}
		seen[trace] = true
		if items[i][2] != kind || items[i][3] != synthetic || items[i][4] != question || items[i][8] != expected {
			t.Errorf("item %d = %v, want kind %s synthetic %v question %q expected %v", i, items[i], kind, synthetic, question, expected)
		}
	}
}

func TestCreateBatchRealOnlyCallSequence(t *testing.T) {
	_, base, lf := env(t, append(realSeeds("price", 2), synth("price", "one_match", 5)...)...)
	pool, tape := sqltape.Pool(t, base)
	lf.setOnGet(func(string) { tape.Note(getTrace) })
	svc := rpc.NewAdminService(rpc.AdminDeps{Pool: pool, Langfuse: lf})
	r := req(2, evalv1.Audience_AUDIENCE_REAL)
	r.DoubleRatio = 0.5

	if _, err := svc.CreateBatch(asLabeler(), r); code(err) != codes.PermissionDenied {
		t.Errorf("labeler: err = %v, want PermissionDenied", err)
	}
	bad := req(0, evalv1.Audience_AUDIENCE_REAL)
	if _, err := svc.CreateBatch(asAdmin(), bad); !statusIs(err, codes.InvalidArgument, "size must be 1..500") {
		t.Errorf("size 0: err = %v, want InvalidArgument", err)
	}
	if got := tape.Calls(); len(got) != 0 {
		t.Errorf("a refused request made calls %q", got)
	}

	create(t, svc, r)
	lock, insert := storeCalls[1:3], storeCalls[3:4]
	want := slices.Concat(loadCalls, []string{getTrace, getTrace, "begin"}, lock, lock, insert, []string{"batch of 2", "commit"})
	if got := tape.Calls(); !slices.Equal(got, want) {
		t.Errorf("calls =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestCreateBatchWithoutTraceReader(t *testing.T) {
	_, pool, _ := env(t, synth("price", "one_match", 2)...)
	svc := rpc.NewAdminService(rpc.AdminDeps{Pool: pool})
	if _, err := svc.CreateBatch(asAdmin(), req(2, evalv1.Audience_AUDIENCE_SYNTHETIC)); !statusIs(err, codes.Unavailable, "langfuse unavailable") {
		t.Errorf("err = %v, want Unavailable", err)
	}
	if _, err := svc.CreateBatch(asAdmin(), req(2, evalv1.Audience_AUDIENCE_REAL)); err != nil {
		t.Errorf("empty draw: err = %v, want an empty batch", err)
	}
}
