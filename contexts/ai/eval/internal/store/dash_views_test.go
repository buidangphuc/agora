package store_test

import (
	"context"
	"testing"
)

func TestDashViewsReflectStoredRunsAndJudgeScores(t *testing.T) {
	p := poolDB(t)
	mustExec(t, p, `INSERT INTO eval_l1_runs (run_id, feature, passed, total) VALUES ('r1', 'price', 18, 20), ('r2', 'price', 7, 10)`)
	mustExec(t, p, `INSERT INTO eval_judge_scores (trace_id, judge, criterion, verdict) VALUES
('t1', 'relevance', 'relevance', 'pass'), ('t2', 'relevance', 'relevance', 'pass'),
('t3', 'relevance', 'relevance', 'fail')`)

	ro := readOnly(t, p)
	for view, q := range map[string]string{
		"l1_pass_rate":    `SELECT SUM(passed), SUM(total) FROM eval_dash.l1_pass_rate WHERE feature = 'price'`,
		"judge_pass_rate": `SELECT SUM(passed), SUM(total) FROM eval_dash.judge_pass_rate WHERE judge = 'relevance' AND criterion = 'relevance'`,
	} {
		want := map[string][2]int{"l1_pass_rate": {25, 30}, "judge_pass_rate": {2, 3}}[view]
		var passed, total int
		if err := ro.QueryRow(context.Background(), q).Scan(&passed, &total); err != nil {
			t.Fatalf("%s: %v", view, err)
		}
		if passed != want[0] || total != want[1] {
			t.Errorf("%s = %d of %d, want %d of %d", view, passed, total, want[0], want[1])
		}
	}
}
