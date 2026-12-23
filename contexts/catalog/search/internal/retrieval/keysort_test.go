package retrieval_test

import (
	"context"
	"testing"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/config"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/retrieval"
	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
)

// D8: a hybrid request (explicit, or defaulted for a non-empty query) with a key
// sort is served by the lexical leg with that sort and page, never fused; the
// k-NN leg (and so RRF, which needs both) is not run.
func TestEngine_KeySortBypassesFusion(t *testing.T) {
	cfg := config.Retrieval{EnableHybridSearch: true, HybridFusionWindow: 200}
	lex := []index.Hit{{ListingID: "z"}, {ListingID: "a"}}
	vec := []index.Hit{{ListingID: "a"}, {ListingID: "z"}}
	for _, sortBy := range []searchv1.SortBy{searchv1.SortBy_SORT_BY_NEWEST, searchv1.SortBy_SORT_BY_PRICE_ASC, searchv1.SortBy_SORT_BY_PRICE_DESC} {
		for _, mode := range []searchv1.SearchMode{searchv1.SearchMode_SEARCH_MODE_HYBRID, searchv1.SearchMode_SEARCH_MODE_UNSPECIFIED} {
			idx := &fakeIndex{lexHits: lex, vecHits: vec}
			e := retrieval.NewEngine(idx, &retrieval.MockEmbedClient{Dim: 4}, nil, cfg)
			res, ran, _, err := e.Execute(context.Background(), retrieval.SearchParams{Query: "q", SortBy: sortBy, SearchMode: mode, From: 20, Size: 5})
			if err != nil || string(ran) != "lexical" {
				t.Fatalf("%v/%v: err=%v", sortBy, mode, err)
			}
			if idx.vecCalled {
				t.Errorf("%v/%v: k-NN leg ran, so the result was fused", sortBy, mode)
			}
			if !idx.lexCalled || idx.lexSort != sortBy || idx.lexFrom != 20 || idx.lexSize != 5 {
				t.Errorf("%v/%v: lexical leg got sort=%v from=%d size=%d", sortBy, mode, idx.lexSort, idx.lexFrom, idx.lexSize)
			}
			if len(res.Hits) != 2 || res.Hits[0].ListingID != "z" {
				t.Errorf("%v/%v: lexical key order not kept: %+v", sortBy, mode, res.Hits)
			}
		}
	}
}

func TestEngine_RelevanceSortStillFuses(t *testing.T) {
	cfg := config.Retrieval{EnableHybridSearch: true, HybridFusionWindow: 200}
	for _, sortBy := range []searchv1.SortBy{searchv1.SortBy_SORT_BY_UNSPECIFIED, searchv1.SortBy_SORT_BY_RELEVANCE} {
		idx := &fakeIndex{lexHits: []index.Hit{{ListingID: "a"}}, vecHits: []index.Hit{{ListingID: "b", Score: 0.9}}}
		e := retrieval.NewEngine(idx, &retrieval.MockEmbedClient{Dim: 4}, nil, cfg)
		res, _, _, err := e.Execute(context.Background(), retrieval.SearchParams{Query: "q", SortBy: sortBy, Size: 10})
		if err != nil {
			t.Fatal(err)
		}
		if !idx.vecCalled || !idx.lexCalled || len(res.Hits) != 2 {
			t.Errorf("%v: expected fusion of both legs, lex=%v vec=%v hits=%+v", sortBy, idx.lexCalled, idx.vecCalled, res.Hits)
		}
	}
}

func TestEngine_BR11_BestSellingRunsOnlyTheLexicalLegInEveryMode(t *testing.T) {
	cfg := config.Retrieval{EnableHybridSearch: true, HybridFusionWindow: 200}
	lex := []index.Hit{{ListingID: "a"}, {ListingID: "c"}, {ListingID: "b"}}
	vec := []index.Hit{{ListingID: "x"}, {ListingID: "b"}}
	for _, mode := range []searchv1.SearchMode{
		searchv1.SearchMode_SEARCH_MODE_UNSPECIFIED, searchv1.SearchMode_SEARCH_MODE_LEXICAL,
		searchv1.SearchMode_SEARCH_MODE_SEMANTIC, searchv1.SearchMode_SEARCH_MODE_HYBRID,
	} {
		idx := &fakeIndex{lexHits: lex, vecHits: vec}
		e := retrieval.NewEngine(idx, &retrieval.MockEmbedClient{Dim: 4}, nil, cfg)
		res, _, _, err := e.Execute(context.Background(), retrieval.SearchParams{Query: "q", SortBy: searchv1.SortBy_SORT_BY_BEST_SELLING, SearchMode: mode, From: 0, Size: 10})
		if err != nil {
			t.Fatalf("%v: %v", mode, err)
		}
		if idx.vecCalled {
			t.Errorf("%v: k-NN leg ran", mode)
		}
		if !idx.lexCalled || idx.lexSort != searchv1.SortBy_SORT_BY_BEST_SELLING {
			t.Errorf("%v: lexical leg sort = %v (called %v)", mode, idx.lexSort, idx.lexCalled)
		}
		if len(res.Hits) != 3 || res.Hits[0].ListingID != "a" || res.Hits[1].ListingID != "c" || res.Hits[2].ListingID != "b" {
			t.Errorf("%v: hits = %+v, want a, c, b and no non-matching listing", mode, res.Hits)
		}
	}
}
