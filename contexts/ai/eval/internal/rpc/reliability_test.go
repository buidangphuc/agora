package rpc_test

import (
	"context"
	"fmt"
	"math"
	"regexp"
	"testing"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"
	"google.golang.org/protobuf/proto"

	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/reliability"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/rpc"
)

type control struct {
	pool  *pgxpool.Pool
	batch string
	n     int
}

func newControl(t *testing.T, pool *pgxpool.Pool) *control {
	t.Helper()
	var id string
	err := pool.QueryRow(context.Background(), `
INSERT INTO eval_batches (size, criterion, audience, features, created_at)
VALUES (1, 'relevance', 'synthetic', '{price}', now() + interval '1 day') RETURNING batch_id::text`).Scan(&id)
	if err != nil {
		t.Fatalf("control batch: %v", err)
	}
	return &control{pool: pool, batch: id}
}

func (c *control) item(t *testing.T, expected string) string {
	t.Helper()
	c.n++
	var exp any
	if expected != "" {
		exp = expected
	}
	var id string
	err := c.pool.QueryRow(context.Background(), `
INSERT INTO eval_items (batch_id, trace_id, kind, synthetic, question, answer, expected_verdict)
VALUES ($1::uuid, $2, 'gold', true, 'q', 'a', $3) RETURNING item_id::text`, c.batch, fmt.Sprintf("ctl-%d-%s", c.n, uuid.NewString()), exp).Scan(&id)
	if err != nil {
		t.Fatalf("control item: %v", err)
	}
	return id
}

func (c *control) answer(t *testing.T, labeler, kind, item, verdict string) {
	t.Helper()
	c.n++
	ctx := context.Background()
	var task string
	err := c.pool.QueryRow(ctx, `
INSERT INTO eval_tasks (batch_id, item_id, labeler_id, kind, position, answered_at)
VALUES ($1::uuid, $2::uuid, $3, $4, $5, now()) RETURNING task_id::text`, c.batch, item, labeler, kind, c.n).Scan(&task)
	if err != nil {
		t.Fatalf("control task: %v", err)
	}
	_, err = c.pool.Exec(ctx, `
INSERT INTO eval_labels (task_id, item_id, labeler_id, trace_id, criterion, verdict, critique, source, mode)
VALUES ($1::uuid, $2::uuid, $3, '', 'relevance', $4, '', 'batch', 'blind')`, task, item, labeler, verdict)
	if err != nil {
		t.Fatalf("control label: %v", err)
	}
}

func (c *control) golds(t *testing.T, labeler string, right, wrong int) {
	t.Helper()
	for i := 0; i < right+wrong; i++ {
		it := c.item(t, "pass")
		v := "pass"
		if i >= right {
			v = "fail"
		}
		c.answer(t, labeler, "gold", it, v)
	}
}

func stats(t *testing.T, admin *rpc.AdminService, size int32, token string) *evalv1.ListLabelerStatsResponse {
	t.Helper()
	r, err := admin.ListLabelerStats(adminCtx("adm"), &evalv1.ListLabelerStatsRequest{PageSize: size, PageToken: token})
	if err != nil {
		t.Fatalf("ListLabelerStats: %v", err)
	}
	return r
}

func only(t *testing.T, r *evalv1.ListLabelerStatsResponse) *evalv1.LabelerStat {
	t.Helper()
	if len(r.GetStats()) != 1 {
		t.Fatalf("stats = %d, want 1", len(r.GetStats()))
	}
	return r.GetStats()[0]
}

func near(a, b float64) bool { return math.Abs(a-b) < 1e-9 }

func TestGoldAccuracyIsComputed_EC07(t *testing.T) {
	admin, _, pool, _ := lenv(t)
	newControl(t, pool).golds(t, "lab-a", 8, 2)
	s := only(t, stats(t, admin, 10, ""))
	if !near(s.GetGoldAccuracy(), 0.8) || s.GetControlSamples() != 10 {
		t.Fatalf("gold_accuracy=%v control_samples=%d, want 0.8 and 10", s.GetGoldAccuracy(), s.GetControlSamples())
	}
	if s.GetWeight() != 1 {
		t.Fatalf("weight = %v, want 1", s.GetWeight())
	}
}

func TestSelfConsistencyIsComputed_EC08(t *testing.T) {
	admin, _, pool, _ := lenv(t)
	c := newControl(t, pool)
	for i := 0; i < 5; i++ {
		it := c.item(t, "")
		c.answer(t, "lab-a", "ordinary", it, "pass")
		second := "pass"
		if i == 4 {
			second = "fail"
		}
		c.answer(t, "lab-a", "repeat", it, second)
	}
	s := only(t, stats(t, admin, 10, ""))
	if !near(s.GetSelfConsistency(), 0.8) || s.GetControlSamples() != 5 {
		t.Fatalf("self_consistency=%v control_samples=%d, want 0.8 and 5", s.GetSelfConsistency(), s.GetControlSamples())
	}
}

func TestSharedDoublesCountAsControlSamples_EC08(t *testing.T) {
	admin, _, pool, _ := lenv(t)
	c := newControl(t, pool)
	c.golds(t, "lab-a", 3, 0)
	for i := 0; i < 4; i++ {
		it := c.item(t, "")
		c.answer(t, "lab-a", "double", it, "pass")
		c.answer(t, "lab-b", "double", it, "pass")
	}
	r := stats(t, admin, 10, "")
	got := map[int32]bool{}
	for _, s := range r.GetStats() {
		got[s.GetControlSamples()] = true
	}
	if len(r.GetStats()) != 2 || !got[7] || !got[4] {
		t.Fatalf("control_samples = %v, want one labeller with 7 and one with 4", got)
	}
}

func TestLabelerCannotReadStats_EC11(t *testing.T) {
	admin, _, _, _ := lenv(t)
	for name, ctx := range map[string]context.Context{
		"labeler":    labelerCtx("lab-a"),
		"buyer":      asBuyer(),
		"anonymous":  context.Background(),
		"run scoped": asUser("svc", "eval.run"),
	} {
		_, err := admin.ListLabelerStats(ctx, &evalv1.ListLabelerStatsRequest{PageSize: 10})
		if c := code(err); c != codes.PermissionDenied && c != codes.Unauthenticated {
			t.Errorf("%s: code %v, want PERMISSION_DENIED", name, c)
		}
	}
	_, err := admin.ListLabelerStats(labelerCtx("lab-a"), &evalv1.ListLabelerStatsRequest{PageSize: 10})
	if code(err) != codes.PermissionDenied {
		t.Fatalf("labeler code %v, want PERMISSION_DENIED", code(err))
	}
}

func TestWeakLabelerKeepsReceivingTasks_EC12(t *testing.T) {
	admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 8)...)
	create(t, admin, req(8, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	newControl(t, pool).golds(t, "lab-weak", 5, 5)
	ctx := labelerCtx("lab-weak")
	r := nextTask(ctx, t, svc)
	if r.Task == nil || r.GetRemaining() != 8 {
		t.Fatalf("weak labeller NextTask task=%v remaining=%d, want a task and 8", r.Task, r.GetRemaining())
	}
	submitPass(ctx, t, svc, r.Task.GetTaskId())
	s := only(t, stats(t, admin, 10, ""))
	if !near(s.GetGoldAccuracy(), 0.5) || s.GetWeight() != 0 {
		t.Fatalf("gold_accuracy=%v weight=%v, want 0.5 and 0", s.GetGoldAccuracy(), s.GetWeight())
	}
}

func TestThresholdBoundaryOverRpc_EC14(t *testing.T) {
	for _, tc := range []struct {
		right, wrong int
		weight       float64
	}{{8, 2, 1}, {7, 3, 0}} {
		t.Run(fmt.Sprintf("%d of 10", tc.right), func(t *testing.T) {
			admin, _, pool, _ := lenv(t)
			newControl(t, pool).golds(t, "lab-a", tc.right, tc.wrong)
			if w := only(t, stats(t, admin, 10, "")).GetWeight(); w != tc.weight {
				t.Fatalf("weight = %v, want %v", w, tc.weight)
			}
		})
	}
}

func TestFewControlAnswersStayProvisionalOverRpc_EC15(t *testing.T) {
	admin, _, pool, _ := lenv(t)
	newControl(t, pool).golds(t, "lab-a", 0, 4)
	s := only(t, stats(t, admin, 10, ""))
	if s.GetWeight() != 1 || s.GetControlSamples() != 4 {
		t.Fatalf("weight=%v control_samples=%d, want 1 and 4", s.GetWeight(), s.GetControlSamples())
	}
}

func TestRecoveredLabelerRegainsWeightOverRpc_EC16(t *testing.T) {
	admin, _, pool, _ := lenv(t)
	c := newControl(t, pool)
	c.golds(t, "lab-a", 5, 5)
	if w := only(t, stats(t, admin, 10, "")).GetWeight(); w != 0 {
		t.Fatalf("weight = %v, want 0", w)
	}
	c.golds(t, "lab-a", 20, 0)
	s := only(t, stats(t, admin, 10, ""))
	if s.GetWeight() != 1 || s.GetControlSamples() != 30 {
		t.Fatalf("weight=%v control_samples=%d, want 1 and 30", s.GetWeight(), s.GetControlSamples())
	}
}

var pseudonymRE = regexp.MustCompile(`^[0-9a-f]{16}$`)

func TestStatsPageAndHideIdentity_EC23(t *testing.T) {
	admin, _, pool, _ := lenv(t)
	c := newControl(t, pool)
	ids := []string{"alice@example.com", "user-1111", "user-2222"}
	for _, id := range ids {
		c.golds(t, id, 6, 0)
	}
	first := stats(t, admin, 2, "")
	if len(first.GetStats()) != 2 || first.GetNextPageToken() == "" {
		t.Fatalf("first page holds %d stats token %q, want 2 and a token", len(first.GetStats()), first.GetNextPageToken())
	}
	second := stats(t, admin, 2, first.GetNextPageToken())
	if len(second.GetStats()) != 1 || second.GetNextPageToken() != "" {
		t.Fatalf("second page holds %d stats token %q, want 1 and empty", len(second.GetStats()), second.GetNextPageToken())
	}
	seen := map[string]bool{}
	for _, s := range append(first.GetStats(), second.GetStats()...) {
		p := s.GetLabelerPseudonym()
		if !pseudonymRE.MatchString(p) {
			t.Errorf("pseudonym %q is not 16 hex chars", p)
		}
		for _, id := range ids {
			if p == id {
				t.Errorf("pseudonym equals the labeller id %q", id)
			}
		}
		if seen[p] {
			t.Errorf("pseudonym %q listed twice across pages", p)
		}
		seen[p] = true
		if n := s.ProtoReflect().Descriptor().Fields().Len(); n != 6 {
			t.Errorf("LabelerStat has %d fields, want 6", n)
		}
	}
	if len(seen) != 3 {
		t.Fatalf("distinct labellers across pages = %d, want 3", len(seen))
	}
	_, err := admin.ListLabelerStats(adminCtx("adm"), &evalv1.ListLabelerStatsRequest{PageSize: 101})
	if code(err) != codes.InvalidArgument {
		t.Fatalf("page_size 101 code %v, want INVALID_ARGUMENT", code(err))
	}
	if r, err := admin.ListLabelerStats(adminCtx("adm"), &evalv1.ListLabelerStatsRequest{PageSize: 100}); err != nil || len(r.GetStats()) != 3 {
		t.Fatalf("page_size 100: err=%v stats=%d, want 3", err, len(r.GetStats()))
	}
	_ = proto.Size
}

func (c *control) sharedDoubles(t *testing.T, a, b string, pairs [][2]string) {
	t.Helper()
	for _, p := range pairs {
		it := c.item(t, "")
		c.answer(t, a, "double", it, p[0])
		c.answer(t, b, "double", it, p[1])
	}
}

func repeatPair(v1, v2 string, n int) [][2]string {
	out := make([][2]string, n)
	for i := range out {
		out[i] = [2]string{v1, v2}
	}
	return out
}

func kappas(r *evalv1.ListLabelerStatsResponse) []float64 {
	var out []float64
	for _, s := range r.GetStats() {
		out = append(out, s.GetKappa())
	}
	return out
}

func TestKappaOfPairOverRpc_EC09(t *testing.T) {
	admin, _, pool, _ := lenv(t)
	c := newControl(t, pool)
	var pairs [][2]string
	pairs = append(pairs, repeatPair("pass", "pass", 8)...)
	pairs = append(pairs, repeatPair("pass", "fail", 2)...)
	pairs = append(pairs, repeatPair("fail", "pass", 2)...)
	pairs = append(pairs, repeatPair("fail", "fail", 8)...)
	c.sharedDoubles(t, "lab-a", "lab-b", pairs)
	r := stats(t, admin, 10, "")
	if len(r.GetStats()) != 2 {
		t.Fatalf("stats = %d, want 2", len(r.GetStats()))
	}
	for _, k := range kappas(r) {
		if !near(k, 0.6) {
			t.Fatalf("kappas = %v, want 0.6 for both", kappas(r))
		}
	}
}

func TestUndefinedKappaIsUnsetAndCallSucceeds_EC10(t *testing.T) {
	for name, n := range map[string]int{"only pass on 20 shared": 20, "only pass on 4 shared": 4} {
		t.Run(name, func(t *testing.T) {
			admin, _, pool, _ := lenv(t)
			c := newControl(t, pool)
			c.sharedDoubles(t, "lab-a", "lab-b", repeatPair("pass", "pass", n))
			r := stats(t, admin, 10, "")
			if len(r.GetStats()) != 2 {
				t.Fatalf("stats = %d, want 2", len(r.GetStats()))
			}
			for _, k := range kappas(r) {
				if k != 0 {
					t.Fatalf("kappa = %v, want unset (0)", k)
				}
			}
		})
	}
}

func TestKappaIsLowestPairwiseNotPooled_EC09(t *testing.T) {
	admin, _, pool, _ := lenv(t)
	c := newControl(t, pool)
	a := []string{"pass", "fail", "pass", "fail", "pass"}
	b := []string{"pass", "fail", "pass", "fail", "pass"}
	cc := []string{"fail", "pass", "fail", "pass", "fail"}
	var withB, withC [][2]string
	for i := range a {
		withB = append(withB, [2]string{a[i], b[i]})
		withC = append(withC, [2]string{a[i], cc[i]})
	}
	c.sharedDoubles(t, "lab-a", "lab-b", withB)
	c.sharedDoubles(t, "lab-a", "lab-c", withC)
	r := stats(t, admin, 10, "")
	if len(r.GetStats()) != 3 {
		t.Fatalf("stats = %d, want 3", len(r.GetStats()))
	}
	var ones, lows int
	for _, k := range kappas(r) {
		switch {
		case near(k, 1):
			ones++
		case near(k, -12.0/13.0):
			lows++
		}
	}
	if ones != 1 || lows != 2 {
		t.Fatalf("kappas = %v, want one 1 (lab-b) and two -12/13 (lab-a lowest pair, lab-c)", kappas(r))
	}
}

func TestConfiguredThresholdsDriveWeight_EC07(t *testing.T) {
	_, _, pool, _ := lenv(t)
	newControl(t, pool).golds(t, "lab-a", 9, 1)
	strict := rpc.NewAdminService(rpc.AdminDeps{Pool: pool, Thresholds: reliability.Thresholds{
		MinGoldAccuracy: 0.95, MinSelfConsistency: 0.8, MinKappa: 0.4, MinControlSamples: 5,
	}})
	if w := only(t, stats(t, strict, 10, "")).GetWeight(); w != 0 {
		t.Fatalf("weight with EVAL_MIN_GOLD_ACCURACY 0.95 and gold accuracy 0.9 = %v, want 0", w)
	}
	lenient := rpc.NewAdminService(rpc.AdminDeps{Pool: pool})
	if w := only(t, stats(t, lenient, 10, "")).GetWeight(); w != 1 {
		t.Fatalf("weight with default thresholds = %v, want 1", w)
	}
}
