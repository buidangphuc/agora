package erasure_test

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/metrics"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/sqltape"
)

var (
	claimCalls = []string{
		"begin",
		"INSERT INTO eval_erasure_events (event_id) VALUES ($1) ON CO",
	}
	buyerCalls = []string{
		"SELECT pg_advisory_xact_lock(hashtextextended($1, 0))",
		"INSERT INTO eval_erased_users (user_hmac) VALUES ($1) ON CON",
		"SELECT trace_id FROM eval_trace_snapshots WHERE user_hmac =",
		"DELETE FROM eval_buyer_feedback WHERE user_hmac = $1",
		"DELETE FROM eval_behaviour WHERE user_hmac = $1",
		"DELETE FROM eval_pending_feedback WHERE principal_id = $1",
		"INSERT INTO eval_score_purge_queue (trace_id) SELECT unnest(",
		"DELETE FROM eval_tasks WHERE item_id IN (SELECT item_id FROM",
		"DELETE FROM eval_tasks WHERE task_id IN (SELECT task_id FROM",
		"DELETE FROM eval_labels WHERE trace_id = ANY($1)",
		"DELETE FROM eval_items WHERE trace_id = ANY($1)",
		"DELETE FROM eval_review_items WHERE trace_id = ANY($1)",
		"DELETE FROM eval_judge_scores WHERE trace_id = ANY($1)",
		"DELETE FROM eval_trace_snapshots WHERE trace_id = ANY($1)",
	}
	labelerCalls = []string{
		"UPDATE eval_labels SET labeler_id = $2 WHERE labeler_id = $1",
		"UPDATE eval_tasks SET labeler_id = $2 WHERE labeler_id = $1",
		"UPDATE eval_labeler_weights SET labeler_id = $2 WHERE labele",
	}
	drainCalls = []string{
		"SELECT trace_id FROM eval_score_purge_queue ORDER BY created",
		"DELETE FROM eval_score_purge_queue WHERE trace_id = $1",
	}
)

func stepNames() []string {
	names := []string{
		"begin erasure", "step claim_event", "step lock_buyer", "step write_tombstone", "step collect_traces",
		"step delete_feedback", "step delete_behaviour", "step delete_pending_votes", "step queue_score_purge",
	}
	names = append(names, slices.Repeat([]string{"step delete_trace_data"}, 7)...)
	return append(names, "step anonymise_labels", "step anonymise_tasks", "step anonymise_weights", "commit erasure")
}

func seedLabeler(t *testing.T, pool *pgxpool.Pool, user string) {
	t.Helper()
	exec(t, pool, `INSERT INTO eval_labels (labeler_id, trace_id, criterion, verdict, source) VALUES ($1, 't-other', 'helpful', 'pass', 'batch')`, user)
	exec(t, pool, `INSERT INTO eval_labeler_weights (labeler_id, weight) VALUES ($1, 1)`, user)
}

func labelerRows(t *testing.T, pool *pgxpool.Pool, user string) int {
	t.Helper()
	return count(t, pool, `SELECT (SELECT count(*) FROM eval_labels WHERE labeler_id = $1 AND source <> 'buyer_thumb') +
	  (SELECT count(*) FROM eval_labeler_weights WHERE labeler_id = $1)`, user)
}

func erasureRows(t *testing.T, pool *pgxpool.Pool) int {
	t.Helper()
	return count(t, pool, `SELECT (SELECT count(*) FROM eval_erasure_events) + (SELECT count(*) FROM eval_erased_users) +
	  (SELECT count(*) FROM eval_score_purge_queue)`)
}

func TestErasureCallSequence(t *testing.T) {
	cases := map[string]struct {
		roles []string
		want  []string
	}{
		"buyer":             {[]string{"buyer"}, slices.Concat(claimCalls, buyerCalls, []string{"commit"}, drainCalls)},
		"labeler":           {[]string{"labeler"}, slices.Concat(claimCalls, labelerCalls, []string{"commit"}, drainCalls[:1])},
		"buyer and labeler": {[]string{"labeler", "buyer"}, slices.Concat(claimCalls, buyerCalls, labelerCalls, []string{"commit"}, drainCalls)},
		"no role":           {nil, slices.Concat(claimCalls, buyerCalls, labelerCalls, []string{"commit"}, drainCalls)},
	}
	for name, tc := range cases {
		t.Run(name, func(t *testing.T) {
			base := newDB(t)
			sc := newFakeScores()
			seedBuyer(t, base, "user-gone", sc, "t-gone")
			seedLabeler(t, base, "user-gone")
			pool, tape := sqltape.Pool(t, base)
			c := newConsumer(pool, sc, metrics.New())
			ev := userErased(t, "e-1", "user-gone", tc.roles...)
			if err := c.Handle(context.Background(), ev); err != nil {
				t.Fatalf("Handle: %v", err)
			}
			if got := tape.Calls(); !slices.Equal(got, tc.want) {
				t.Errorf("calls =\n%s\nwant\n%s", strings.Join(got, "\n"), strings.Join(tc.want, "\n"))
			}
			tape.Reset(0)
			if err := c.Handle(context.Background(), ev); err != nil {
				t.Fatalf("redelivery: %v", err)
			}
			if got, want := tape.Calls(), append(slices.Clone(claimCalls), "rollback"); !slices.Equal(got, want) {
				t.Errorf("redelivery calls = %q, want %q", got, want)
			}
		})
	}
}

func TestErasureFailureAtEachStatementRollsBack(t *testing.T) {
	base := newDB(t)
	sc := newFakeScores()
	seedBuyer(t, base, "user-gone", sc, "t-gone")
	seedLabeler(t, base, "user-gone")
	pool, tape := sqltape.Pool(t, base)
	m := metrics.New()
	c := newConsumer(pool, sc, m)
	ev := userErased(t, "e-1", "user-gone")
	inTx := slices.Concat(claimCalls, buyerCalls, labelerCalls, []string{"commit"})
	buyerBefore, labelerBefore := buyerRows(t, base, "user-gone", "t-gone"), labelerRows(t, base, "user-gone")
	names := stepNames()
	if len(names) != len(inTx) {
		t.Fatalf("%d step names for %d statements", len(names), len(inTx))
	}
	for i, statement := range inTx {
		tape.Reset(i + 1)
		err := c.Handle(context.Background(), ev)
		if !errors.Is(err, context.Canceled) || isPermanent(err) {
			t.Fatalf("failure at %q: err = %v, want the retryable cause", statement, err)
		}
		if !strings.Contains(err.Error(), names[i]+":") {
			t.Errorf("failure at %q: err = %v, want it to name %q", statement, err, names[i])
		}
		if strings.Contains(err.Error(), "user-gone") || strings.Contains(err.Error(), userHMAC("user-gone")) {
			t.Errorf("failure at %q: error identifies the user: %v", statement, err)
		}
		want := slices.Clone(inTx[:i+1])
		if statement != "begin" && statement != "commit" {
			want = append(want, "rollback")
		}
		if got := tape.Calls(); !slices.Equal(got, want) {
			t.Errorf("failure at %q: calls =\n%s\nwant\n%s", statement, strings.Join(got, "\n"), strings.Join(want, "\n"))
		}
		if b, l, n := buyerRows(t, base, "user-gone", "t-gone"), labelerRows(t, base, "user-gone"), erasureRows(t, base); b != buyerBefore || l != labelerBefore || n != 0 {
			t.Fatalf("failure at %q: buyer rows %d labeler rows %d erasure rows %d, want %d, %d and 0", statement, b, l, n, buyerBefore, labelerBefore)
		}
		if !sc.has("score-t-gone") {
			t.Fatalf("failure at %q: Langfuse score deleted before the commit", statement)
		}
	}
	if got := malformedTotal(t, m); got != 0 {
		t.Errorf("eval_erasure_malformed_total = %v, want 0", got)
	}
	tape.Reset(len(inTx) + 1)
	if err := c.Handle(context.Background(), ev); err != nil {
		t.Fatalf("drain failure after the commit: err = %v, want nil", err)
	}
	if b, l := buyerRows(t, base, "user-gone", "t-gone"), labelerRows(t, base, "user-gone"); b != 0 || l != 0 {
		t.Errorf("rows after the retry: buyer %d labeler %d, want 0", b, l)
	}
	if n := count(t, base, `SELECT count(*) FROM eval_score_purge_queue WHERE trace_id = 't-gone'`); n != 1 || !sc.has("score-t-gone") {
		t.Errorf("purge queue rows = %d, want the undrained trace kept for the sweep", n)
	}
}
