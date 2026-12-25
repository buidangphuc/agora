package analytics_test

import (
	"fmt"
	"testing"
	"time"
)

func TestArmGuardrails(t *testing.T) {
	pool := newDB(t)
	for i := 1; i <= 100; i++ {
		tags := []string{"assistant"}
		if i <= 5 {
			tags = append(tags, "guard_error")
		}
		seed(t, pool, trace{id: fmt.Sprintf("r%03d", i), user: fmt.Sprintf("h-r%03d", i), arm: "A", tags: tags, latency: float64(i), cost: 0.002})
	}
	for i := 1; i <= 20; i++ {
		seed(t, pool, trace{id: fmt.Sprintf("s%03d", i), tags: []string{"assistant", "synthetic"}, arm: "A", latency: 5000, cost: 0.5})
	}
	pull(t, puller(pool, &fakeConsent{all: true}, &fakeSource{}))
	replies, _, _, errRate, p95, cost := armMetrics(t, pool, "A", "2026-11-30")
	if replies != 100 {
		t.Errorf("replies = %d, want 100", replies)
	}
	if errRate == nil || !near(*errRate, 0.05) {
		t.Errorf("error_rate = %v, want 0.05", errRate)
	}
	if p95 == nil || !near(*p95, 95) {
		t.Errorf("p95_latency_ms = %v, want 95", p95)
	}
	if cost == nil || !near(*cost, 0.002) {
		t.Errorf("token_cost = %v, want 0.002", cost)
	}
	var columns string
	if err := readOnly(t, pool).QueryRow(t.Context(), `SELECT string_agg(column_name::text, ',' ORDER BY ordinal_position) FROM information_schema.columns
WHERE table_schema = 'eval_dash' AND table_name = 'ab_arm_metrics'`).Scan(&columns); err != nil {
		t.Fatal(err)
	}
	if want := "arm,day,replies,card_click_rate,add_to_cart_rate,error_rate,p95_latency_ms,token_cost"; columns != want {
		t.Errorf("arm view columns = %s, want %s", columns, want)
	}
}

func TestDayBucketUTC(t *testing.T) {
	pool := newDB(t)
	seed(t, pool, trace{id: "d1", user: "h-d1", arm: "A", ts: time.Date(2026, 11, 29, 23, 59, 59, 0, time.UTC)})
	seed(t, pool, trace{id: "d2", user: "h-d2", arm: "A", ts: time.Date(2026, 11, 30, 0, 0, 0, 0, time.UTC)})
	pull(t, puller(pool, &fakeConsent{all: true}, &fakeSource{}))
	rows, err := pool.Query(t.Context(), `SELECT day::text, replies FROM eval_ab_daily WHERE arm = 'A' ORDER BY day`)
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	got := map[string]int64{}
	for rows.Next() {
		var d string
		var n int64
		if err := rows.Scan(&d, &n); err != nil {
			t.Fatal(err)
		}
		got[d] = n
	}
	if len(got) != 2 || got["2026-11-29"] != 1 || got["2026-11-30"] != 1 {
		t.Errorf("eval_ab_daily = %v, want one row with replies 1 for each of 2026-11-29 and 2026-11-30", got)
	}
}

func TestArmWithoutFiguresHasNoLatencyAndNoCost(t *testing.T) {
	pool := newDB(t)
	seed(t, pool, trace{id: "n1", arm: "A", noStats: true})
	seed(t, pool, trace{id: "m1", arm: "B", latency: 40, cost: 0.004})
	seed(t, pool, trace{id: "m2", arm: "B", noStats: true})
	for range 2 {
		pull(t, puller(pool, &fakeConsent{all: true}, &fakeSource{}))
	}
	replies, _, _, _, p95, cost := armMetrics(t, pool, "A", "2026-11-30")
	if replies != 1 || p95 != nil || cost != nil {
		t.Errorf("arm A = %d replies, p95 %v, cost %v, want 1 reply and NULL for both", replies, p95, cost)
	}
	replies, _, _, _, p95, cost = armMetrics(t, pool, "B", "2026-11-30")
	if replies != 2 || p95 == nil || *p95 != 40 || cost == nil || !near(*cost, 0.004) {
		t.Errorf("arm B = %d replies, p95 %v, cost %v, want 2, 40 and 0.004", replies, p95, cost)
	}
}
