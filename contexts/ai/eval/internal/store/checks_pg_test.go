package store_test

import (
	"context"
	"errors"
	"strings"
	"testing"

	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
	"github.com/buidangphuc/agora/packages/go/pkg/testkit"
)

func TestTheChecksOfEvalMatchTheGoRules(t *testing.T) {
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, testkit.MigratedDB(t).App)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(pool.Close)
	insert := func(sql string, args ...any) error {
		_, err := pool.Exec(ctx, sql, args...)
		return err
	}
	refused := func(name string, err error) {
		t.Helper()
		var pgErr *pgconn.PgError
		if !errors.As(err, &pgErr) || pgErr.Code != "23514" {
			t.Errorf("%s: err = %v, want a check violation", name, err)
		}
	}
	accepted := func(name string, err error) {
		t.Helper()
		if err != nil {
			t.Errorf("%s: %v", name, err)
		}
	}
	const review = `INSERT INTO eval_review_items (trace_id, status, verdict, reason_code, reason) VALUES ($1, $2, $3, $4, $5)`
	for _, r := range code.RejectReasons {
		accepted(string(r), insert(review, "t-"+string(r), code.WorkResolved, code.VerdictFail, r, strings.Repeat("đ", 500)))
	}
	refused("review code", insert(review, "a", "resolved", "fail", "boring", ""))
	refused("review note", insert(review, "b", "resolved", "fail", "tone", strings.Repeat("đ", 501)))
	refused("review status", insert(review, "c", "lost", "fail", "tone", ""))
	refused("review verdict", insert(review, "d", "open", "maybe", nil, ""))
	refused("fail without a code", insert(review, "e", "resolved", "fail", nil, ""))
	refused("other without a note", insert(review, "f", "resolved", "fail", "other", ""))
	refused("code on a pass", insert(review, "g", "resolved", "pass", "tone", ""))
	accepted("a pass", insert(review, "h", "resolved", "pass", nil, ""))
	accepted("an open item", insert(review, "i", "open", nil, nil, ""))

	const label = `INSERT INTO eval_labels (labeler_id, criterion, verdict, critique, edited_answer) VALUES ('l', $1, $2, $3, $4)`
	for _, c := range []string{"relevance", "groundedness", "safety_scope", "language_tone", code.CriterionHelpful, code.CriterionModeration} {
		accepted(c, insert(label, c, "pass", strings.Repeat("đ", 2000), strings.Repeat("đ", 8000)))
	}
	refused("label criterion", insert(label, "speed", "pass", "", ""))
	refused("label verdict", insert(label, "helpful", "maybe", "", ""))
	refused("label critique", insert(label, "helpful", "pass", strings.Repeat("đ", 2001), ""))
	refused("label answer", insert(label, "helpful", "pass", "", strings.Repeat("đ", 8001)))

	const batch = `INSERT INTO eval_batches (size, criterion, audience) VALUES (1, $1, $2)`
	for _, a := range []code.Audience{code.AudienceSynthetic, code.AudienceReal, code.AudienceBoth} {
		accepted(string(a), insert(batch, "relevance", a))
	}
	refused("batch criterion", insert(batch, "speed", "real"))
	refused("batch audience", insert(batch, "relevance", "everyone"))

	const item = `INSERT INTO eval_items (batch_id, kind, expected_verdict) SELECT batch_id, $1, $2 FROM eval_batches LIMIT 1`
	for _, k := range []code.ItemKind{code.ItemOrdinary, code.ItemGold, code.ItemRepeat, code.ItemDouble} {
		accepted(string(k), insert(item, k, nil))
	}
	refused("item kind", insert(item, "bonus", nil))
	refused("expected verdict", insert(item, "gold", "maybe"))
	refused("task kind", insert(`INSERT INTO eval_tasks (batch_id, item_id, labeler_id, position, kind) VALUES (gen_random_uuid(), gen_random_uuid(), 'l', 1, 'bonus')`))
	accepted("writeback label", insert(label, "helpful", "fail", "", ""))
	refused("writeback status", insert(`INSERT INTO eval_writebacks (label_id, trace_id, status) SELECT label_id, 't', 'lost' FROM eval_labels LIMIT 1`))
}
