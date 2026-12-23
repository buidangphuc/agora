package rpc_test

import (
	"context"
	"sync"
	"testing"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/writeback"
	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

type recordingScores struct {
	mu     sync.Mutex
	scores []langfuse.Score
}

func (r *recordingScores) CreateScore(_ context.Context, s langfuse.Score) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.scores = append(r.scores, s)
	return nil
}

func (r *recordingScores) snapshot() []langfuse.Score {
	r.mu.Lock()
	defer r.mu.Unlock()
	return append([]langfuse.Score(nil), r.scores...)
}

func TestSubmitLabelEnqueuesAndWorkerWritesScore_EJ07(t *testing.T) {
	admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 2)...)
	create(t, admin, req(2, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	ctx := labelerCtx("lab-a")
	task := nextTask(ctx, t, svc).GetTask()
	if _, err := svc.SubmitLabel(ctx, &evalv1.SubmitLabelRequest{TaskId: task.GetTaskId(), Verdict: evalv1.Verdict_VERDICT_FAIL, Critique: "off topic"}); err != nil {
		t.Fatalf("SubmitLabel: %v", err)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_writebacks`); n != 1 {
		t.Fatalf("writeback rows = %d, want 1", n)
	}
	sink := &recordingScores{}
	w := writeback.New(writeback.Config{Pool: pool, Scores: sink, PseudonymKey: "k"})
	if err := w.RunOnce(context.Background()); err != nil {
		t.Fatalf("RunOnce: %v", err)
	}
	trace, _, _ := taskItem(t, pool, task.GetTaskId())
	got := sink.snapshot()
	if len(got) != 1 || got[0].TraceID != trace || got[0].Name != "human_relevance" || got[0].Value != "fail" || got[0].Comment != "off topic" {
		t.Fatalf("scores = %+v", got)
	}
	if got[0].Metadata["labeller"] != writeback.Pseudonym("k", "lab-a") {
		t.Fatalf("labeller = %q", got[0].Metadata["labeller"])
	}
}

func TestSubmitLabelSucceedsWhenScoresUnavailable_EJ08(t *testing.T) {
	admin, svc, pool, _ := lenv(t, syntheticGrid([]string{"price"}, 2)...)
	create(t, admin, req(2, evalv1.Audience_AUDIENCE_SYNTHETIC, "price"))
	ctx := labelerCtx("lab-a")
	submitPass(ctx, t, svc, nextTask(ctx, t, svc).GetTask().GetTaskId())
	if n := count(t, pool, `SELECT count(*) FROM eval_labels`); n != 1 {
		t.Fatalf("labels = %d", n)
	}
	if n := count(t, pool, `SELECT count(*) FROM eval_writebacks`); n != 1 {
		t.Fatalf("writeback rows = %d, want 1", n)
	}
}

func TestAdminRealTraceWritebackHasNoComment_EJ09(t *testing.T) {
	admin, svc, pool, _ := lenv(t, realSeeds("price", 3)...)
	create(t, admin, req(2, evalv1.Audience_AUDIENCE_REAL, "price"))
	ctx := adminCtx("admin-1")
	task := nextTask(ctx, t, svc).GetTask()
	if _, err := svc.SubmitLabel(ctx, &evalv1.SubmitLabelRequest{TaskId: task.GetTaskId(), Verdict: evalv1.Verdict_VERDICT_FAIL, Critique: "user phone 0901234567"}); err != nil {
		t.Fatalf("SubmitLabel: %v", err)
	}
	sink := &recordingScores{}
	if err := writeback.New(writeback.Config{Pool: pool, Scores: sink, PseudonymKey: "k"}).RunOnce(context.Background()); err != nil {
		t.Fatal(err)
	}
	got := sink.snapshot()
	if len(got) != 1 || got[0].Comment != "" {
		t.Fatalf("scores = %+v", got)
	}
	var critique string
	if err := pool.QueryRow(context.Background(), `SELECT critique FROM eval_labels`).Scan(&critique); err != nil || critique != "user phone 0901234567" {
		t.Fatalf("critique in eval_db = %q err=%v", critique, err)
	}
}
