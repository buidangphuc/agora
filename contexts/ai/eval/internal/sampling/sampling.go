package sampling

import (
	"math/rand/v2"
	"slices"
	"strings"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/code"
	"github.com/buidangphuc/agora/contexts/ai/eval/internal/langfuse"
)

type Audience int

const (
	AudienceSynthetic Audience = iota + 1
	AudienceReal
	AudienceBoth
)

type Candidate struct {
	TraceID   string
	Feature   string
	Scenario  string
	Synthetic bool
}

func tagValue(tags []string, prefix string) string {
	for _, t := range tags {
		if v, ok := strings.CutPrefix(t, prefix); ok {
			return v
		}
	}
	return ""
}

func CandidateFromTrace(tr langfuse.Trace) Candidate {
	c := Candidate{TraceID: tr.ID, Feature: tagValue(tr.Tags, code.TagPrefixFeature), Synthetic: slices.Contains(tr.Tags, code.TagSynthetic)}
	if c.Synthetic {
		c.Scenario = tagValue(tr.Tags, code.TagPrefixScenario)
	}
	return c
}

func stratumKey(c Candidate) string {
	if c.Synthetic {
		return "syn/" + c.Feature + "/" + c.Scenario
	}
	return "real/" + c.Feature
}

func Draw(pool []Candidate, size int, audience Audience, features []string, rng *rand.Rand) []Candidate {
	strata := map[string][]Candidate{}
	for _, c := range pool {
		if c.Synthetic && audience == AudienceReal || !c.Synthetic && audience == AudienceSynthetic {
			continue
		}
		if len(features) > 0 && !slices.Contains(features, c.Feature) {
			continue
		}
		k := stratumKey(c)
		strata[k] = append(strata[k], c)
	}
	if len(strata) == 0 || size <= 0 {
		return nil
	}
	keys := make([]string, 0, len(strata))
	for k := range strata {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	quota := make(map[string]int, len(keys))
	base, rem := size/len(keys), size%len(keys)
	for _, k := range keys {
		quota[k] = base
	}
	for _, i := range rng.Perm(len(keys))[:rem] {
		quota[keys[i]]++
	}
	var out []Candidate
	for _, k := range keys {
		members := slices.Clone(strata[k])
		rng.Shuffle(len(members), func(i, j int) { members[i], members[j] = members[j], members[i] })
		out = append(out, members[:min(quota[k], len(members))]...)
	}
	return out
}
