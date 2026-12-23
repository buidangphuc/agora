package rpc_test

import (
	"context"
	"fmt"
	"math"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	"google.golang.org/grpc/codes"

	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/rpc"
)

type agreeItem struct {
	trace   string
	ts      time.Time
	judges  map[string]string
	human   string
	labeler string
}

func seedAgreement(t *testing.T, pool *pgxpool.Pool, items ...agreeItem) {
	t.Helper()
	ctx := context.Background()
	for _, it := range items {
		if _, err := pool.Exec(ctx, `INSERT INTO eval_trace_snapshots (trace_id, request_id, user_hmac, tags, feature, trace_ts) VALUES ($1, 'req-' || $1, 'h', '{assistant}', 'price', $2)`, it.trace, it.ts); err != nil {
			t.Fatal(err)
		}
		for j, v := range it.judges {
			if _, err := pool.Exec(ctx, `INSERT INTO eval_judge_scores (trace_id, judge, criterion, verdict, scored_at) VALUES ($1, $2, $2, $3, now())`, it.trace, j, v); err != nil {
				t.Fatal(err)
			}
		}
		if it.human == "" {
			continue
		}
		labeler := it.labeler
		if labeler == "" {
			labeler = "lab-1"
		}
		var batch, item, task string
		if err := pool.QueryRow(ctx, `INSERT INTO eval_batches (size, criterion, audience, features) VALUES (1, 'relevance', 'synthetic', '{price}') RETURNING batch_id::text`).Scan(&batch); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO eval_items (batch_id, trace_id, synthetic, question, answer) VALUES ($1::uuid, $2, true, 'q', 'a') RETURNING item_id::text`, batch, it.trace).Scan(&item); err != nil {
			t.Fatal(err)
		}
		if err := pool.QueryRow(ctx, `INSERT INTO eval_tasks (batch_id, item_id, labeler_id, position, answered_at) VALUES ($1::uuid, $2::uuid, $3, 1, now()) RETURNING task_id::text`, batch, item, labeler).Scan(&task); err != nil {
			t.Fatal(err)
		}
		for _, crit := range []string{"relevance", "groundedness"} {
			if crit == "groundedness" && it.judges["groundedness"] == "" {
				continue
			}
			if crit == "groundedness" {
				if err := pool.QueryRow(ctx, `INSERT INTO eval_tasks (batch_id, item_id, labeler_id, position, answered_at) VALUES ($1::uuid, $2::uuid, $3, 2, now()) RETURNING task_id::text`, batch, item, labeler).Scan(&task); err != nil {
					t.Fatal(err)
				}
			}
			if _, err := pool.Exec(ctx, `INSERT INTO eval_labels (task_id, item_id, labeler_id, trace_id, criterion, verdict, source) VALUES ($1::uuid, $2::uuid, $3, $4, $5, $6, 'batch')`, task, item, labeler, it.trace, crit, it.human); err != nil {
				t.Fatal(err)
			}
		}
	}
}

func relevance(trace string, ts time.Time, judge, human string) agreeItem {
	return agreeItem{trace: trace, ts: ts, judges: map[string]string{"relevance": judge}, human: human}
}

func rowFor(t *testing.T, rows []*evalv1.JudgeAgreement, judge, day string) *evalv1.JudgeAgreement {
	t.Helper()
	for _, r := range rows {
		if r.GetJudge() == judge && r.GetDay() == day {
			return r
		}
	}
	t.Fatalf("no row %s %s in %v", judge, day, rows)
	return nil
}

func agree(t *testing.T, svc *rpc.AdminService, from, to, judge string) *evalv1.GetJudgeAgreementResponse {
	t.Helper()
	r, err := svc.GetJudgeAgreement(asAdmin(), &evalv1.GetJudgeAgreementRequest{FromDay: from, ToDay: to, Judge: judge})
	if err != nil {
		t.Fatalf("GetJudgeAgreement: %v", err)
	}
	return r
}

func TestGetJudgeAgreementPrecisionRecall_EJ01(t *testing.T) {
	svc, pool, _ := env(t)
	ts := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	var items []agreeItem
	n := 0
	add := func(c int, j, h string) {
		for i := 0; i < c; i++ {
			n++
			items = append(items, relevance(fmt.Sprintf("tr-%d", n), ts, j, h))
		}
	}
	add(8, "fail", "fail")
	add(2, "fail", "pass")
	add(4, "pass", "fail")
	add(4, "pass", "pass")
	seedAgreement(t, pool, items...)
	r := rowFor(t, agree(t, svc, "2026-12-01", "2026-12-01", "relevance").GetRows(), "relevance", "2026-12-01")
	if math.Abs(r.GetPrecisionFail()-0.8) > 1e-9 || math.Abs(r.GetRecallFail()-8.0/12.0) > 1e-9 || r.GetCompared() != 18 {
		t.Fatalf("row = %v", r)
	}
}

func TestGetJudgeAgreementDayBucketUTC_EJ11(t *testing.T) {
	svc, pool, _ := env(t)
	seedAgreement(t, pool,
		relevance("tr-a", time.Date(2026, 11, 29, 23, 59, 59, 0, time.UTC), "fail", "fail"),
		relevance("tr-b", time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC), "fail", "fail"),
	)
	rows := agree(t, svc, "2026-11-29", "2026-11-30", "").GetRows()
	if rowFor(t, rows, "relevance", "2026-11-29").GetCompared() != 1 || rowFor(t, rows, "relevance", "2026-11-30").GetCompared() != 1 {
		t.Fatalf("rows = %v", rows)
	}
}

func TestGetJudgeAgreementRangeInclusiveAndFiltered_EJ11(t *testing.T) {
	svc, pool, _ := env(t)
	seedAgreement(t, pool,
		relevance("tr-a", time.Date(2026, 11, 28, 12, 0, 0, 0, time.UTC), "fail", "fail"),
		relevance("tr-b", time.Date(2026, 11, 29, 12, 0, 0, 0, time.UTC), "fail", "fail"),
		relevance("tr-c", time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC), "fail", "fail"),
	)
	rows := agree(t, svc, "2026-11-29", "2026-11-30", "").GetRows()
	if len(rows) != 1 || rows[0].GetDay() != "2026-11-29" {
		t.Fatalf("rows = %v", rows)
	}
}

func TestGetJudgeAgreementSeparatePerJudge_EJ04(t *testing.T) {
	svc, pool, _ := env(t)
	ts := time.Date(2026, 12, 2, 8, 0, 0, 0, time.UTC)
	seedAgreement(t, pool,
		agreeItem{trace: "tr-1", ts: ts, judges: map[string]string{"relevance": "fail", "groundedness": "pass"}, human: "fail"},
		agreeItem{trace: "tr-2", ts: ts, judges: map[string]string{"relevance": "pass", "groundedness": "pass"}, human: "pass"},
	)
	all := agree(t, svc, "2026-12-02", "2026-12-02", "").GetRows()
	if len(all) != 2 {
		t.Fatalf("rows = %v", all)
	}
	rel := rowFor(t, all, "relevance", "2026-12-02")
	gr := rowFor(t, all, "groundedness", "2026-12-02")
	if rel.GetPrecisionFail() != 1 || rel.GetRecallFail() != 1 || gr.GetRecallFail() != 0 || gr.GetCompared() != 2 {
		t.Fatalf("rel=%v gr=%v", rel, gr)
	}
	only := agree(t, svc, "2026-12-02", "2026-12-02", "groundedness").GetRows()
	if len(only) != 1 || only[0].GetJudge() != "groundedness" {
		t.Fatalf("filtered = %v", only)
	}
}

func TestGetJudgeAgreementNoHumanLabels_EJ03(t *testing.T) {
	svc, pool, _ := env(t)
	seedAgreement(t, pool, relevance("tr-1", time.Date(2026, 12, 3, 8, 0, 0, 0, time.UTC), "fail", ""))
	r := rowFor(t, agree(t, svc, "2026-12-03", "2026-12-03", "").GetRows(), "relevance", "2026-12-03")
	if r.GetCompared() != 0 {
		t.Fatalf("row = %v", r)
	}
}

func TestGetJudgeAgreementRejectsBadRequests_EJ05(t *testing.T) {
	svc, _, _ := env(t)
	cases := map[string]*evalv1.GetJudgeAgreementRequest{
		"inverted range": {FromDay: "2026-12-05", ToDay: "2026-12-01"},
		"unknown judge":  {FromDay: "2026-12-01", ToDay: "2026-12-05", Judge: "tone"},
	}
	for name, r := range cases {
		_, err := svc.GetJudgeAgreement(asAdmin(), r)
		if code(err) != codes.InvalidArgument {
			t.Fatalf("%s: code = %v, err = %v", name, code(err), err)
		}
	}
}

func TestGetJudgeAgreementSingleDayRangeAccepted_EJ05(t *testing.T) {
	svc, _, _ := env(t)
	if _, err := svc.GetJudgeAgreement(asAdmin(), &evalv1.GetJudgeAgreementRequest{FromDay: "2026-12-05", ToDay: "2026-12-05"}); err != nil {
		t.Fatalf("single day range: %v", err)
	}
}

func TestGetJudgeAgreementDeniedToLabeler_EJ06(t *testing.T) {
	svc, _, _ := env(t)
	_, err := svc.GetJudgeAgreement(asLabeler(), &evalv1.GetJudgeAgreementRequest{FromDay: "2026-12-01", ToDay: "2026-12-02"})
	if code(err) != codes.PermissionDenied {
		t.Fatalf("code = %v, err = %v", code(err), err)
	}
}
