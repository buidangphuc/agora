package reliability_test

import (
	"math"
	"testing"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/reliability"
)

func gold(answers, correct int) reliability.Metrics {
	return reliability.Metrics{GoldAnswers: answers, GoldCorrect: correct}
}

func TestDefaultThresholds_EC14(t *testing.T) {
	th := reliability.DefaultThresholds()
	if th.MinGoldAccuracy != 0.8 || th.MinSelfConsistency != 0.8 || th.MinKappa != 0.4 || th.MinControlSamples != 5 {
		t.Fatalf("defaults = %+v", th)
	}
}

func TestMetricDefinitions_EC07_EC08(t *testing.T) {
	m := reliability.Metrics{GoldAnswers: 10, GoldCorrect: 8, RepeatPairs: 5, RepeatEqual: 4, SharedDoubles: 3}
	if g, ok := m.GoldAccuracy(); !ok || math.Abs(g-0.8) > 1e-9 {
		t.Fatalf("gold accuracy = %v ok=%v", g, ok)
	}
	if s, ok := m.SelfConsistency(); !ok || math.Abs(s-0.8) > 1e-9 {
		t.Fatalf("self consistency = %v ok=%v", s, ok)
	}
	if n := m.ControlSamples(); n != 18 {
		t.Fatalf("control samples = %d, want 18", n)
	}
	var empty reliability.Metrics
	if _, ok := empty.GoldAccuracy(); ok {
		t.Fatal("gold accuracy set without samples")
	}
	if _, ok := empty.SelfConsistency(); ok {
		t.Fatal("self consistency set without samples")
	}
	if empty.ControlSamples() != 0 {
		t.Fatal("control samples without answers")
	}
}

func TestThresholdBoundary_EC14(t *testing.T) {
	th := reliability.DefaultThresholds()
	if w := reliability.Weight(gold(10, 8), th); w != 1 {
		t.Fatalf("accuracy exactly 0.8: weight %v, want 1", w)
	}
	if w := reliability.Weight(gold(10, 7), th); w != 0 {
		t.Fatalf("accuracy 0.7: weight %v, want 0", w)
	}
}

func TestThresholdBoundarySelfAndKappa_EC14(t *testing.T) {
	th := reliability.DefaultThresholds()
	if w := reliability.Weight(reliability.Metrics{RepeatPairs: 10, RepeatEqual: 8}, th); w != 1 {
		t.Fatalf("self consistency exactly 0.8: weight %v, want 1", w)
	}
	if w := reliability.Weight(reliability.Metrics{RepeatPairs: 10, RepeatEqual: 7}, th); w != 0 {
		t.Fatalf("self consistency 0.7: weight %v, want 0", w)
	}
	k := 0.4
	if w := reliability.Weight(reliability.Metrics{SharedDoubles: 10, Kappa: &k}, th); w != 1 {
		t.Fatalf("kappa exactly 0.4: weight %v, want 1", w)
	}
	k = 0.39
	if w := reliability.Weight(reliability.Metrics{SharedDoubles: 10, Kappa: &k}, th); w != 0 {
		t.Fatalf("kappa 0.39: weight %v, want 0", w)
	}
}

func TestProvisional_EC15(t *testing.T) {
	th := reliability.DefaultThresholds()
	m := gold(4, 0)
	if w := reliability.Weight(m, th); w != 1 {
		t.Fatalf("4 wrong gold answers: weight %v, want provisional 1", w)
	}
	if m.ControlSamples() != 4 {
		t.Fatalf("control samples = %d", m.ControlSamples())
	}
	if w := reliability.Weight(gold(5, 0), th); w != 0 {
		t.Fatalf("5 wrong gold answers: weight %v, want 0", w)
	}
}

func TestEachMetricHasItsOwnSampleMinimum_EC15(t *testing.T) {
	th := reliability.DefaultThresholds()
	m := reliability.Metrics{GoldAnswers: 10, GoldCorrect: 10, RepeatPairs: 4, RepeatEqual: 0}
	if w := reliability.Weight(m, th); w != 1 {
		t.Fatalf("repeat pairs under minimum must not count: weight %v, want 1", w)
	}
	m.RepeatPairs = 5
	if w := reliability.Weight(m, th); w != 0 {
		t.Fatalf("5 inconsistent repeat pairs: weight %v, want 0", w)
	}
}

func TestWeightRecovers_EC16(t *testing.T) {
	th := reliability.DefaultThresholds()
	labels := []reliability.WeightedVerdict{}
	before := reliability.Weight(gold(10, 5), th)
	if before != 0 {
		t.Fatalf("weak labeller weight %v, want 0", before)
	}
	labels = append(labels, reliability.WeightedVerdict{Verdict: "fail", Weight: before}, reliability.WeightedVerdict{Verdict: "pass", Weight: 1}, reliability.WeightedVerdict{Verdict: "fail", Weight: 1})
	if v, ok := reliability.Consensus(labels); !ok || v != "pass" {
		t.Fatalf("consensus while weak = %q ok=%v, want pass", v, ok)
	}
	after := reliability.Weight(gold(30, 25), th)
	if after != 1 {
		t.Fatalf("recovered labeller weight %v, want 1", after)
	}
	labels[0].Weight = after
	if v, ok := reliability.Consensus(labels); !ok || v != "fail" {
		t.Fatalf("earlier label must count again after recovery, got consensus %q ok=%v", v, ok)
	}
}

func TestWeightZeroExcluded_EC13(t *testing.T) {
	ls := []reliability.WeightedVerdict{{Verdict: "fail", Weight: 0}, {Verdict: "pass", Weight: 1}}
	if v, ok := reliability.Consensus(ls); !ok || v != "pass" {
		t.Fatalf("consensus = %q ok=%v, want pass", v, ok)
	}
}

func TestConsensusMajorityAndExclusion_EC13(t *testing.T) {
	if v, ok := reliability.Consensus([]reliability.WeightedVerdict{{Verdict: "fail", Weight: 1}, {Verdict: "fail", Weight: 1}, {Verdict: "pass", Weight: 1}}); !ok || v != "fail" {
		t.Fatalf("2 of 3 fail: %q ok=%v", v, ok)
	}
	if v, ok := reliability.Consensus([]reliability.WeightedVerdict{{Verdict: "fail", Weight: 1}, {Verdict: "pass", Weight: 1}}); !ok || v != "pass" {
		t.Fatalf("tie is not fail: %q ok=%v", v, ok)
	}
	if _, ok := reliability.Consensus([]reliability.WeightedVerdict{{Verdict: "fail", Weight: 0}, {Verdict: "pass", Weight: 0}}); ok {
		t.Fatal("total weight 0 must be excluded")
	}
	if _, ok := reliability.Consensus(nil); ok {
		t.Fatal("no labels must be excluded")
	}
}
