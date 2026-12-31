package reliability

import (
	"math"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
)

type Thresholds struct {
	MinGoldAccuracy    float64
	MinSelfConsistency float64
	MinKappa           float64
	MinControlSamples  int
}

func DefaultThresholds() Thresholds {
	return Thresholds{MinGoldAccuracy: 0.8, MinSelfConsistency: 0.8, MinKappa: 0.4, MinControlSamples: 5}
}

type Metrics struct {
	GoldAnswers   int
	GoldCorrect   int
	RepeatPairs   int
	RepeatEqual   int
	SharedDoubles int
	Kappa         *float64
}

func (m Metrics) GoldAccuracy() (float64, bool) {
	if m.GoldAnswers == 0 {
		return 0, false
	}
	return float64(m.GoldCorrect) / float64(m.GoldAnswers), true
}

func (m Metrics) SelfConsistency() (float64, bool) {
	if m.RepeatPairs == 0 {
		return 0, false
	}
	return float64(m.RepeatEqual) / float64(m.RepeatPairs), true
}

func (m Metrics) ControlSamples() int { return m.GoldAnswers + m.RepeatPairs + m.SharedDoubles }

func Weight(m Metrics, th Thresholds) float64 {
	if g, ok := m.GoldAccuracy(); ok && m.GoldAnswers >= th.MinControlSamples && g < th.MinGoldAccuracy {
		return 0
	}
	if s, ok := m.SelfConsistency(); ok && m.RepeatPairs >= th.MinControlSamples && s < th.MinSelfConsistency {
		return 0
	}
	if m.Kappa != nil && m.SharedDoubles >= th.MinControlSamples && *m.Kappa < th.MinKappa {
		return 0
	}
	return 1
}

func CohenKappa[T ~string](a, b []T) (float64, bool) {
	n := len(a)
	if n != len(b) || n < 5 {
		return 0, false
	}
	ca, cb := map[T]int{}, map[T]int{}
	agree := 0
	for i := range a {
		ca[a[i]]++
		cb[b[i]]++
		if a[i] == b[i] {
			agree++
		}
	}
	total := float64(n)
	po := float64(agree) / total
	pe := 0.0
	for k, x := range ca {
		pe += (float64(x) / total) * (float64(cb[k]) / total)
	}
	if pe >= 1 {
		return 0, false
	}
	k := (po - pe) / (1 - pe)
	if math.IsNaN(k) {
		return 0, false
	}
	return k, true
}

type WeightedVerdict struct {
	Verdict code.Verdict
	Weight  float64
}

func Consensus(ls []WeightedVerdict) (code.Verdict, bool) {
	var pass, fail float64
	for _, l := range ls {
		if l.Weight <= 0 {
			continue
		}
		if l.Verdict == code.VerdictFail {
			fail += l.Weight
		} else {
			pass += l.Weight
		}
	}
	if pass+fail == 0 {
		return "", false
	}
	if fail > pass {
		return code.VerdictFail, true
	}
	return code.VerdictPass, true
}
