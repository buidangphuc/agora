package sampling_test

import (
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/sampling"
)

func trace(tags ...string) langfuse.Trace {
	return langfuse.Trace{ID: "t1", Timestamp: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC), RequestID: "req-t1", Tags: tags}
}

func TestSyntheticOnlyFromTag_EL08(t *testing.T) {
	cases := []struct {
		name string
		tags []string
		want bool
	}{
		{"tagged synthetic", []string{"assistant", "synthetic", "feature:price", "scenario:one_match"}, true},
		{"assistant only", []string{"assistant", "feature:price"}, false},
		{"lookalike tag value", []string{"assistant", "feature:price", "synthetic:true"}, false},
		{"different case", []string{"assistant", "feature:price", "Synthetic"}, false},
		{"scenario tag without synthetic", []string{"assistant", "feature:price", "scenario:one_match"}, false},
		{"no tags", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := sampling.CandidateFromTrace(trace(tc.tags...)).Synthetic; got != tc.want {
				t.Fatalf("Synthetic = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestCandidateCarriesFeatureAndScenario_EL08(t *testing.T) {
	c := sampling.CandidateFromTrace(trace("assistant", "synthetic", "arm:control", "feature:stock", "scenario:no_match"))
	if c.TraceID != "t1" || c.Feature != "stock" || c.Scenario != "no_match" || !c.Synthetic {
		t.Fatalf("candidate = %+v", c)
	}
}

func TestRealTraceHasNoScenario_EL08(t *testing.T) {
	c := sampling.CandidateFromTrace(trace("assistant", "feature:price", "scenario:one_match"))
	if c.Scenario != "" || c.Synthetic {
		t.Fatalf("a real trace must not carry a scenario: %+v", c)
	}
}
