package sampling_test

import (
	"fmt"
	"math/rand/v2"
	"slices"
	"testing"

	"github.com/buidangphuc/agora/contexts/ai/eval/internal/sampling"
)

var scenarios = []string{"one_match", "many_matches", "no_match", "out_of_scope"}

func synthPool(feature, scenario string, n int) []sampling.Candidate {
	out := make([]sampling.Candidate, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, sampling.Candidate{
			TraceID: fmt.Sprintf("s-%s-%s-%d", feature, scenario, i), Feature: feature, Scenario: scenario, Synthetic: true,
		})
	}
	return out
}

func realPool(feature string, n int) []sampling.Candidate {
	out := make([]sampling.Candidate, 0, n)
	for i := 0; i < n; i++ {
		out = append(out, sampling.Candidate{TraceID: fmt.Sprintf("r-%s-%d", feature, i), Feature: feature})
	}
	return out
}

func stratumKey(c sampling.Candidate) string {
	if c.Synthetic {
		return "syn/" + c.Feature + "/" + c.Scenario
	}
	return "real/" + c.Feature
}

func countByStratum(cs []sampling.Candidate) map[string]int {
	m := map[string]int{}
	for _, c := range cs {
		m[stratumKey(c)]++
	}
	return m
}

func distinct(cs []sampling.Candidate) bool {
	seen := map[string]bool{}
	for _, c := range cs {
		if seen[c.TraceID] {
			return false
		}
		seen[c.TraceID] = true
	}
	return true
}

func rng(seed uint64) *rand.Rand { return rand.New(rand.NewPCG(seed, seed*7+1)) }

func eightStrata(per int) []sampling.Candidate {
	var pool []sampling.Candidate
	for _, f := range []string{"price", "stock"} {
		for _, s := range scenarios {
			pool = append(pool, synthPool(f, s, per)...)
		}
	}
	return pool
}

func TestBatchDrawsEqualQuotaPerStratum_EB01(t *testing.T) {
	got := sampling.Draw(eightStrata(200), 40, sampling.AudienceSynthetic, []string{"price", "stock"}, rng(1))
	if len(got) != 40 {
		t.Fatalf("drew %d, want 40", len(got))
	}
	if !distinct(got) {
		t.Fatal("trace ids are not distinct")
	}
	by := countByStratum(got)
	if len(by) != 8 {
		t.Fatalf("strata drawn = %d, want 8: %v", len(by), by)
	}
	for k, n := range by {
		if n != 5 {
			t.Errorf("stratum %s holds %d, want 5", k, n)
		}
	}
}

func TestFeatureFilterRestrictsPool_EB01(t *testing.T) {
	pool := append(eightStrata(50), synthPool("cod", "one_match", 50)...)
	got := sampling.Draw(pool, 8, sampling.AudienceSynthetic, []string{"price"}, rng(2))
	if len(got) != 8 {
		t.Fatalf("drew %d, want 8", len(got))
	}
	for _, c := range got {
		if c.Feature != "price" {
			t.Errorf("feature %s drawn outside the requested list", c.Feature)
		}
	}
}

func TestEmptyFeatureListMeansAllFeatures_EB01(t *testing.T) {
	pool := append(eightStrata(50), synthPool("cod", "one_match", 50)...)
	got := sampling.Draw(pool, 18, sampling.AudienceSynthetic, nil, rng(3))
	by := countByStratum(got)
	if len(by) != 9 {
		t.Fatalf("strata drawn = %d, want 9: %v", len(by), by)
	}
	for k, n := range by {
		if n != 2 {
			t.Errorf("stratum %s holds %d, want 2", k, n)
		}
	}
}

func TestRemainderRandomStrata_EB27(t *testing.T) {
	var pool []sampling.Candidate
	for _, s := range scenarios {
		pool = append(pool, synthPool("price", s, 100)...)
	}
	seen := map[string]bool{}
	for i := uint64(0); i < 20; i++ {
		got := sampling.Draw(pool, 10, sampling.AudienceSynthetic, []string{"price"}, rng(100+i))
		if len(got) != 10 {
			t.Fatalf("run %d drew %d, want 10", i, len(got))
		}
		by := countByStratum(got)
		var threes []string
		for k, n := range by {
			switch n {
			case 3:
				threes = append(threes, k)
			case 2:
			default:
				t.Fatalf("run %d stratum %s holds %d, want 2 or 3", i, k, n)
			}
		}
		if len(threes) != 2 {
			t.Fatalf("run %d: %d strata hold 3, want 2", i, len(threes))
		}
		slices.Sort(threes)
		seen[threes[0]+"|"+threes[1]] = true
	}
	if len(seen) < 2 {
		t.Fatalf("the strata holding 3 never changed over 20 batches: %v", seen)
	}
}

func TestAudienceBothQuotaOverUnion_EB28(t *testing.T) {
	pool := append(synthPool("price", "one_match", 50), realPool("price", 50)...)
	got := sampling.Draw(pool, 100, sampling.AudienceBoth, nil, rng(4))
	if len(got) != 100 {
		t.Fatalf("drew %d, want 100", len(got))
	}
	by := countByStratum(got)
	if len(by) != 2 || by["syn/price/one_match"] != 50 || by["real/price"] != 50 {
		t.Fatalf("strata = %v, want 50 synthetic and 50 real", by)
	}
}

func TestAudienceBothQuotaIsSplitAcrossUnionNotPerAudience_EB28(t *testing.T) {
	pool := append(synthPool("price", "one_match", 200), realPool("price", 200)...)
	got := sampling.Draw(pool, 10, sampling.AudienceBoth, nil, rng(5))
	by := countByStratum(got)
	if by["syn/price/one_match"] != 5 || by["real/price"] != 5 {
		t.Fatalf("strata = %v, want 5 and 5", by)
	}
}

func TestAudienceSyntheticExcludesReal_EB01(t *testing.T) {
	pool := append(synthPool("price", "one_match", 30), realPool("price", 30)...)
	for _, c := range sampling.Draw(pool, 20, sampling.AudienceSynthetic, nil, rng(6)) {
		if !c.Synthetic {
			t.Fatalf("real trace %s drawn for AUDIENCE_SYNTHETIC", c.TraceID)
		}
	}
}

func TestAudienceRealExcludesSynthetic_EB01(t *testing.T) {
	pool := append(synthPool("price", "one_match", 30), realPool("price", 30)...)
	got := sampling.Draw(pool, 20, sampling.AudienceReal, nil, rng(7))
	if len(got) != 20 {
		t.Fatalf("drew %d, want 20", len(got))
	}
	for _, c := range got {
		if c.Synthetic {
			t.Fatalf("synthetic trace %s drawn for AUDIENCE_REAL", c.TraceID)
		}
	}
}

func TestRealStratifiedByFeatureOnly_EB28(t *testing.T) {
	var pool []sampling.Candidate
	for _, f := range []string{"price", "stock"} {
		pool = append(pool, realPool(f, 40)...)
	}
	by := countByStratum(sampling.Draw(pool, 20, sampling.AudienceReal, nil, rng(8)))
	if by["real/price"] != 10 || by["real/stock"] != 10 {
		t.Fatalf("strata = %v, want 10 per feature", by)
	}
}

func TestShortStratumDrawnInFull_EB03(t *testing.T) {
	var pool []sampling.Candidate
	for _, f := range []string{"price", "stock"} {
		for _, s := range scenarios {
			n := 200
			if f == "stock" && s == "no_match" {
				n = 8
			}
			pool = append(pool, synthPool(f, s, n)...)
		}
	}
	got := sampling.Draw(pool, 160, sampling.AudienceSynthetic, []string{"price", "stock"}, rng(9))
	if len(got) != 148 {
		t.Fatalf("drew %d, want 148", len(got))
	}
	by := countByStratum(got)
	if by["syn/stock/no_match"] != 8 {
		t.Errorf("short stratum holds %d, want 8", by["syn/stock/no_match"])
	}
	if by["syn/price/one_match"] != 20 {
		t.Errorf("full stratum holds %d, want 20", by["syn/price/one_match"])
	}
	if !distinct(got) {
		t.Error("trace ids are not distinct")
	}
}

func TestDifferentSeedsDifferentSamples_EB02(t *testing.T) {
	pool := eightStrata(200)
	a := sampling.Draw(pool, 20, sampling.AudienceSynthetic, nil, rng(11))
	b := sampling.Draw(pool, 20, sampling.AudienceSynthetic, nil, rng(12))
	ids := func(cs []sampling.Candidate) []string {
		out := make([]string, 0, len(cs))
		for _, c := range cs {
			out = append(out, c.TraceID)
		}
		slices.Sort(out)
		return out
	}
	if slices.Equal(ids(a), ids(b)) {
		t.Fatal("two draws with different random sources returned the same item set")
	}
}

func TestSameSeedSameSample_EB02(t *testing.T) {
	pool := eightStrata(200)
	a := sampling.Draw(pool, 20, sampling.AudienceSynthetic, nil, rng(13))
	b := sampling.Draw(pool, 20, sampling.AudienceSynthetic, nil, rng(13))
	if !slices.Equal(a, b) {
		t.Fatal("the same seed must reproduce the same draw")
	}
}

func TestDrawDoesNotMutatePool_EB01(t *testing.T) {
	pool := eightStrata(20)
	before := slices.Clone(pool)
	sampling.Draw(pool, 16, sampling.AudienceSynthetic, nil, rng(14))
	if !slices.Equal(before, pool) {
		t.Fatal("Draw reordered or modified the input pool")
	}
}

func TestEmptyPoolDrawsNothing_EB03(t *testing.T) {
	if got := sampling.Draw(nil, 10, sampling.AudienceBoth, nil, rng(15)); len(got) != 0 {
		t.Fatalf("drew %d from an empty pool", len(got))
	}
}
