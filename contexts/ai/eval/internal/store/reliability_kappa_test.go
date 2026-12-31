package store

import (
	"fmt"
	"math"
	"testing"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
)

func TestKappaIsLowestPairwiseNotPooled_EC09(t *testing.T) {
	var all []answer
	a := []code.Verdict{"pass", "fail", "pass", "fail", "pass"}
	b := []code.Verdict{"pass", "fail", "pass", "fail", "pass"}
	c := []code.Verdict{"fail", "pass", "fail", "pass", "fail"}
	for i := range a {
		withB, withC := fmt.Sprintf("ib-%d", i), fmt.Sprintf("ic-%d", i)
		all = append(all,
			answer{labeler: "a", kind: "double", item: withB, verdict: a[i]},
			answer{labeler: "b", kind: "double", item: withB, verdict: b[i]},
			answer{labeler: "a", kind: "double", item: withC, verdict: a[i]},
			answer{labeler: "c", kind: "double", item: withC, verdict: c[i]},
		)
	}
	got := map[string]*float64{}
	for _, r := range computeReliability(all) {
		got[r.LabelerID] = r.Metrics.Kappa
	}
	want := map[string]float64{"a": -12.0 / 13.0, "b": 1, "c": -12.0 / 13.0}
	for l, w := range want {
		k := got[l]
		if k == nil || math.Abs(*k-w) > 1e-9 {
			t.Fatalf("kappa[%s] = %v, want %v", l, k, w)
		}
	}
}
