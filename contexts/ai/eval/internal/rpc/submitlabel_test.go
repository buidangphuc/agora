package rpc_test

import (
	"context"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"google.golang.org/grpc/codes"

	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

const cp = "ầ"

func TestSubmitCountsLabel_EB12(t *testing.T) {
	admin, svc, _, _ := lenv(t, syntheticGrid([]string{"price"}, 8)...)
	id := create(t, admin, req(8, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	ctx := labelerCtx("lab-a")
	first := nextTask(ctx, t, svc)
	resp, err := svc.SubmitLabel(ctx, &evalv1.SubmitLabelRequest{
		TaskId: first.Task.GetTaskId(), Verdict: evalv1.Verdict_VERDICT_FAIL, Critique: "wrong price", EditedAnswer: "the right answer",
	})
	if err != nil {
		t.Fatalf("SubmitLabel: %v", err)
	}
	if resp == nil || resp.ProtoReflect().Descriptor().Fields().Len() != 0 {
		t.Fatalf("response = %v, want empty SubmitLabelResponse", resp)
	}
	if r := report(t, admin, id); r.GetOrdinaryDone() != 1 || r.GetControlsDone() != 0 {
		t.Fatalf("report ordinary_done=%d controls_done=%d, want 1 and 0", r.GetOrdinaryDone(), r.GetControlsDone())
	}
	second := nextTask(ctx, t, svc)
	if second.Task == nil || second.Task.GetTaskId() == first.Task.GetTaskId() {
		t.Fatalf("next task = %v, want a different task", second.Task)
	}
}

func TestSubmitStoresFields_EB20(t *testing.T) {
	admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 8)...)
	create(t, admin, req(8, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	ctx := labelerCtx("lab-a")
	first := nextTask(ctx, t, svc)
	if _, err := svc.SubmitLabel(ctx, &evalv1.SubmitLabelRequest{
		TaskId: first.Task.GetTaskId(), Verdict: evalv1.Verdict_VERDICT_FAIL, Critique: "wrong price", EditedAnswer: "the right answer",
	}); err != nil {
		t.Fatalf("SubmitLabel: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labels`); n != 1 {
		t.Fatalf("labels = %d, want 1", n)
	}
	var verdict, critique, edited, mode, source, labeler string
	err := pool.QueryRow(context.Background(), `
SELECT lower(verdict), critique, edited_answer, mode, source, labeler_id FROM eval_labels WHERE task_id = $1::uuid`,
		first.Task.GetTaskId()).Scan(&verdict, &critique, &edited, &mode, &source, &labeler)
	if err != nil {
		t.Fatalf("read label: %v", err)
	}
	if verdict != "fail" || critique != "wrong price" || edited != "the right answer" || mode != "blind" || source != "batch" || labeler != "lab-a" {
		t.Fatalf("stored = %q %q %q %q %q %q", verdict, critique, edited, mode, source, labeler)
	}
}

func TestInvalidSubmissionsRejected_EB13(t *testing.T) {
	cases := map[string]*evalv1.SubmitLabelRequest{
		"unspecified verdict":  {Verdict: evalv1.Verdict_VERDICT_UNSPECIFIED, Critique: "x"},
		"fail without reason":  {Verdict: evalv1.Verdict_VERDICT_FAIL},
		"critique 2001 points": {Verdict: evalv1.Verdict_VERDICT_FAIL, Critique: strings.Repeat(cp, 2001)},
		"edited 8001 points":   {Verdict: evalv1.Verdict_VERDICT_PASS, EditedAnswer: strings.Repeat(cp, 8001)},
	}
	for name, r := range cases {
		t.Run(name, func(t *testing.T) {
			admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 8)...)
			create(t, admin, req(8, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
			ctx := labelerCtx("lab-a")
			first := nextTask(ctx, t, svc)
			r.TaskId = first.Task.GetTaskId()
			if _, err := svc.SubmitLabel(ctx, r); code(err) != codes.InvalidArgument {
				t.Fatalf("code = %v, want InvalidArgument", code(err))
			}
			if n := count(t, pool, `SELECT count(*) FROM eval_labels`); n != 0 {
				t.Fatalf("%d labels stored", n)
			}
			if n := count(t, pool, `SELECT count(*) FROM eval_tasks WHERE answered_at IS NOT NULL`); n != 0 {
				t.Fatalf("%d tasks answered", n)
			}
			if again := nextTask(ctx, t, svc); again.Task.GetTaskId() != first.Task.GetTaskId() {
				t.Fatal("task changed after a rejected submit")
			}
		})
	}
}

func TestBoundaryTextSizesAccepted_EB14(t *testing.T) {
	admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 8)...)
	create(t, admin, req(8, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	ctx := labelerCtx("lab-a")
	long := nextTask(ctx, t, svc)
	if _, err := svc.SubmitLabel(ctx, &evalv1.SubmitLabelRequest{
		TaskId: long.Task.GetTaskId(), Verdict: evalv1.Verdict_VERDICT_FAIL,
		Critique: strings.Repeat(cp, 2000), EditedAnswer: strings.Repeat(cp, 8000),
	}); err != nil {
		t.Fatalf("boundary FAIL: %v", err)
	}
	pass := nextTask(ctx, t, svc)
	if _, err := svc.SubmitLabel(ctx, &evalv1.SubmitLabelRequest{TaskId: pass.Task.GetTaskId(), Verdict: evalv1.Verdict_VERDICT_PASS}); err != nil {
		t.Fatalf("PASS with empty critique: %v", err)
	}
	var cl, el int
	err := pool.QueryRow(context.Background(), `
SELECT char_length(critique), char_length(edited_answer) FROM eval_labels WHERE task_id = $1::uuid`, long.Task.GetTaskId()).Scan(&cl, &el)
	if err != nil {
		t.Fatal(err)
	}
	if cl != 2000 || el != 8000 {
		t.Fatalf("stored lengths %d and %d, want 2000 and 8000", cl, el)
	}
}

func TestSecondSubmitRejected_EB15(t *testing.T) {
	admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 8)...)
	create(t, admin, req(8, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	ctx := labelerCtx("lab-a")
	first := nextTask(ctx, t, svc)
	if _, err := svc.SubmitLabel(ctx, &evalv1.SubmitLabelRequest{TaskId: first.Task.GetTaskId(), Verdict: evalv1.Verdict_VERDICT_FAIL, Critique: "first"}); err != nil {
		t.Fatal(err)
	}
	_, err := svc.SubmitLabel(ctx, &evalv1.SubmitLabelRequest{TaskId: first.Task.GetTaskId(), Verdict: evalv1.Verdict_VERDICT_PASS})
	if code(err) != codes.AlreadyExists {
		t.Fatalf("code = %v, want AlreadyExists", code(err))
	}
	var v, c string
	if err := pool.QueryRow(context.Background(), `SELECT lower(verdict), critique FROM eval_labels WHERE task_id = $1::uuid`, first.Task.GetTaskId()).Scan(&v, &c); err != nil {
		t.Fatal(err)
	}
	if v != "fail" || c != "first" {
		t.Fatalf("first label changed to %q %q", v, c)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labels`); n != 1 {
		t.Fatalf("labels = %d, want 1", n)
	}
}

func TestOtherLabelersTaskNotFound_EB16(t *testing.T) {
	admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 8)...)
	create(t, admin, req(8, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	a := nextTask(labelerCtx("lab-a"), t, svc)
	nextTask(labelerCtx("lab-b"), t, svc)
	_, err := svc.SubmitLabel(labelerCtx("lab-b"), &evalv1.SubmitLabelRequest{TaskId: a.Task.GetTaskId(), Verdict: evalv1.Verdict_VERDICT_PASS})
	if code(err) != codes.NotFound {
		t.Fatalf("code = %v, want NotFound", code(err))
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labels`); n != 0 {
		t.Fatalf("%d labels stored", n)
	}
}

func TestSubmitLabelNeedsScope_EB19(t *testing.T) {
	admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 8)...)
	create(t, admin, req(8, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	a := nextTask(labelerCtx("lab-a"), t, svc)
	r := &evalv1.SubmitLabelRequest{TaskId: a.Task.GetTaskId(), Verdict: evalv1.Verdict_VERDICT_PASS}
	if _, err := svc.SubmitLabel(asBuyer(), r); code(err) != codes.PermissionDenied {
		t.Fatalf("buyer code = %v, want PermissionDenied", code(err))
	}
	if _, err := svc.SubmitLabel(context.Background(), r); code(err) != codes.Unauthenticated {
		t.Fatalf("anonymous code = %v, want Unauthenticated", code(err))
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labels`); n != 0 {
		t.Fatalf("%d labels stored", n)
	}
}

func TestSubmitUnknownTaskNotFound_EL03(t *testing.T) {
	_, svc, _, _ := lenv(t)
	_, err := svc.SubmitLabel(labelerCtx("lab-a"), &evalv1.SubmitLabelRequest{TaskId: uuid.NewString(), Verdict: evalv1.Verdict_VERDICT_PASS})
	if code(err) != codes.NotFound {
		t.Fatalf("code = %v, want NotFound", code(err))
	}
}

func TestNextTaskP95_EB11(t *testing.T) {
	_, svc, pool, _ := lenv(t)
	bulkBatch(t, pool, 1000)
	ds := concurrently(50, func(i int) time.Duration {
		start := time.Now()
		r, err := svc.NextTask(labelerCtx(uuid.NewString()), &evalv1.NextTaskRequest{})
		d := time.Since(start)
		if err != nil || r.Task == nil || r.GetRemaining() != 1000 {
			t.Errorf("labeler %d: err=%v task=%v remaining=%d", i, err, r.GetTask(), r.GetRemaining())
		}
		return d
	})
	if got := p95(ds); got > 200*time.Millisecond {
		t.Fatalf("p95 = %v, limit 200ms", got)
	}
}

func TestSubmitLabelP95_EB22(t *testing.T) {
	_, svc, pool, lf := lenv(t)
	bulkBatch(t, pool, 100)
	ctxs := make([]context.Context, 50)
	tasks := make([]string, 50)
	for i := range ctxs {
		ctxs[i] = labelerCtx(uuid.NewString())
		tasks[i] = nextTask(ctxs[i], t, svc).Task.GetTaskId()
	}
	lf.setFail(errors.New("langfuse down"))
	ds := concurrently(50, func(i int) time.Duration {
		start := time.Now()
		_, err := svc.SubmitLabel(ctxs[i], &evalv1.SubmitLabelRequest{TaskId: tasks[i], Verdict: evalv1.Verdict_VERDICT_FAIL, Critique: "x"})
		d := time.Since(start)
		if err != nil {
			t.Errorf("labeler %d: %v", i, err)
		}
		return d
	})
	if got := p95(ds); got > 300*time.Millisecond {
		t.Fatalf("p95 = %v, limit 300ms", got)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_labels`); n != 50 {
		t.Fatalf("labels = %d, want 50", n)
	}
}
