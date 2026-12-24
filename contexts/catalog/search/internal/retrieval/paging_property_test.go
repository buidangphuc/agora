package retrieval_test

import (
	"context"
	"fmt"
	"maps"
	"math/big"
	"testing"

	"pgregory.net/rapid"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/config"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/retrieval"
	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
)

type rankedIndex struct {
	fakeIndex
	lex, sem []string
}

func rankedHits(ids []string, from, size int) index.SearchResult {
	res := index.SearchResult{Total: int64(len(ids))}
	for _, id := range ids[min(from, len(ids)):min(from+size, len(ids))] {
		res.Hits = append(res.Hits, index.Hit{ListingID: id, Score: 1})
	}
	return res
}

func (r *rankedIndex) Search(_ context.Context, _ string, _ map[string]string, _ string, _, _ int64, _ int32, _ searchv1.SortBy, from, size int) (index.SearchResult, error) {
	return rankedHits(r.lex, from, size), nil
}

func (r *rankedIndex) SearchVector(_ context.Context, _ []float32, _ map[string]string, _ string, _, _ int64, _ int32, _ searchv1.SortBy, from, size int) (index.SearchResult, error) {
	return rankedHits(r.sem, from, size), nil
}

type constantEmbed struct{}

func (constantEmbed) Embed(context.Context, string) ([]float32, error) { return []float32{1}, nil }

func (constantEmbed) EmbedBatch(context.Context, []string) ([][]float32, error) { return nil, nil }

func fusedScores(lex, sem []string, lexWeight, semWeight int64) map[string]*big.Rat {
	scores := map[string]*big.Rat{}
	add := func(leg []string, weight int64) {
		for i, id := range leg {
			if scores[id] == nil {
				scores[id] = new(big.Rat)
			}
			scores[id].Add(scores[id], big.NewRat(weight, int64(60+i+1)))
		}
	}
	add(lex, lexWeight)
	add(sem, semWeight)
	return scores
}

func requireBestFirstWithoutRepeats(rt *rapid.T, joined []string, scores map[string]*big.Rat, count int) {
	if len(joined) != count {
		rt.Fatalf("pages hold %d listings, want %d", len(joined), count)
	}
	left := maps.Clone(scores)
	for i, id := range joined {
		if left[id] == nil {
			rt.Fatalf("listing %s at position %d is repeated or unknown", id, i)
		}
		if i > 0 && scores[id].Cmp(scores[joined[i-1]]) > 0 {
			rt.Fatalf("listing %s at position %d has a better fused score than %s before it", id, i, joined[i-1])
		}
		delete(left, id)
	}
	for id, score := range left {
		if score.Cmp(scores[joined[count-1]]) > 0 {
			rt.Fatalf("listing %s has a better fused score than the last listing shown but is on no page", id)
		}
	}
}

func readHybridPages(t *testing.T, lex, sem []string, lexWeight, semWeight int64, size, end int) []string {
	t.Helper()
	engine := retrieval.NewEngine(&rankedIndex{lex: lex, sem: sem}, constantEmbed{}, nil, config.Retrieval{
		EnableHybridSearch: true, HybridFusionWindow: 200, HybridRRFK: 60, SemanticMinScore: -1,
		LexicalWeight: float64(lexWeight), SemanticWeight: float64(semWeight),
	})
	var joined []string
	for from := 0; from+size <= end; from += size {
		res, mode, _, err := engine.Execute(context.Background(), retrieval.SearchParams{
			Query: "shoes", SearchMode: searchv1.SearchMode_SEARCH_MODE_HYBRID, From: from, Size: size,
		})
		if err != nil || mode != retrieval.ModeHybrid {
			t.Fatalf("page at %d: mode %s, err %v", from, mode, err)
		}
		for _, h := range res.Hits {
			joined = append(joined, h.ListingID)
		}
	}
	return joined
}

func drawLeg(rt *rapid.T, label string, catalogue []string, size int) []string {
	return rapid.Permutation(catalogue).Draw(rt, label)[:size]
}

func TestProperty_HybridPagesInsideTheFusionWindowShowEveryListingOnceBestFirst(t *testing.T) {
	const window = 200
	rapid.Check(t, func(rt *rapid.T) {
		catalogue := make([]string, rapid.IntRange(window, 2*window).Draw(rt, "catalogue"))
		for i := range catalogue {
			catalogue[i] = fmt.Sprintf("l%03d", i)
		}
		lex := drawLeg(rt, "lexical", catalogue, rapid.IntRange(1, window).Draw(rt, "lexical size"))
		sem := drawLeg(rt, "semantic", catalogue, rapid.IntRange(1, window).Draw(rt, "semantic size"))
		lexWeight, semWeight := rapid.Int64Range(1, 3).Draw(rt, "lexical weight"), rapid.Int64Range(1, 3).Draw(rt, "semantic weight")
		size := rapid.IntRange(1, 50).Draw(rt, "page size")

		scores := fusedScores(lex, sem, lexWeight, semWeight)
		joined := readHybridPages(t, lex, sem, lexWeight, semWeight, size, window)
		requireBestFirstWithoutRepeats(rt, joined, scores, min(len(scores), window/size*size))
	})
}

func TestHybridPagesStayDisjointWhenBothLegsRankAListingBelowTheFirstFifty(t *testing.T) {
	leg := func(prefix string) []string {
		ids := numbered(prefix, 80)
		ids[54] = "both"
		return ids
	}
	joined := readHybridPages(t, leg("lex"), leg("sem"), 1, 1, 20, 200)
	seen := map[string]int{}
	for _, id := range joined {
		seen[id]++
	}
	if len(joined) != 159 || len(seen) != 159 || joined[0] != "both" {
		t.Errorf("pages hold %d listings, %d distinct, first %s; want 159 distinct with both first", len(joined), len(seen), joined[0])
	}
}

type facetedRankedIndex struct{ rankedIndex }

func (f *facetedRankedIndex) FacetsForIDs(_ context.Context, ids []string, _ map[string]string) (index.Facets, error) {
	return index.Facets{Categories: []index.FacetBucket{{Key: "fused", Count: int64(len(ids))}}}, nil
}

func TestHybridTotalPromisesOnlyPagesThatHoldListings(t *testing.T) {
	for name, tc := range map[string]struct {
		lexical, size int
		total         int64
	}{
		"lexical matches inside the window":                    {lexical: 150, size: 20, total: 200},
		"lexical matches inside the window, last page crosses": {lexical: 150, size: 30, total: 200},
		"lexical matches fill the window":                      {lexical: 200, size: 20, total: 200},
		"lexical matches beyond the window":                    {lexical: 250, size: 20, total: 250},
		"lexical matches beyond the window, a page crosses":    {lexical: 250, size: 30, total: 250},
	} {
		t.Run(name, func(t *testing.T) {
			idx := &facetedRankedIndex{rankedIndex{lex: numbered("lex", tc.lexical), sem: numbered("sem", 200)}}
			engine := retrieval.NewEngine(idx, constantEmbed{}, nil, config.Retrieval{
				EnableHybridSearch: true, HybridFusionWindow: 200, SemanticMinScore: -1,
			})
			for from := 0; from < int(tc.total); from += tc.size {
				res, mode, _, err := engine.Execute(context.Background(), retrieval.SearchParams{
					Query: "shoes", SearchMode: searchv1.SearchMode_SEARCH_MODE_HYBRID, From: from, Size: tc.size,
				})
				if err != nil {
					t.Fatal(err)
				}
				if res.Total != tc.total {
					t.Errorf("page at %d: total = %d, want %d", from, res.Total, tc.total)
				}
				if want := min(tc.size, int(tc.total)-from); len(res.Hits) != want {
					t.Errorf("page at %d holds %d listings, want %d", from, len(res.Hits), want)
				}
				if mode == retrieval.ModeHybrid && tc.lexical <= 200 && res.Facets.Categories[0].Count != tc.total {
					t.Errorf("page at %d: facets count %d listings, want %d", from, res.Facets.Categories[0].Count, tc.total)
				}
			}
		})
	}
}
