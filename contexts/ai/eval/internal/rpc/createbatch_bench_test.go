package rpc_test

import (
	"fmt"
	"testing"
	"time"

	evalv1 "github.com/buidangphuc/agora/packages/go/gen/platform/eval/v1"
)

func TestCreateBatch500Within30s_EB24(t *testing.T) {
	var seeds []seed
	for _, f := range []string{"price", "stock", "returns", "cod", "general"} {
		for _, s := range scenarioIDs {
			for i := 0; i < 250; i++ {
				seeds = append(seeds, seed{id: fmt.Sprintf("b-%s-%s-%d", f, s, i), feature: f, scenario: s, synthetic: true})
			}
		}
	}
	svc, pool, _ := env(t, seeds...)
	if n := count(t, pool, `SELECT count(*) FROM eval_trace_snapshots`); n != 5000 {
		t.Fatalf("snapshots = %d, want 5000", n)
	}
	start := time.Now()
	id := create(t, svc, req(500, evalv1.Audience_AUDIENCE_SYNTHETIC))
	if d := time.Since(start); d > 30*time.Second {
		t.Fatalf("CreateBatch took %v, limit 30s", d)
	}
	if r := report(t, svc, id); r.GetSize() != 500 {
		t.Fatalf("size = %d, want 500", r.GetSize())
	}
}
