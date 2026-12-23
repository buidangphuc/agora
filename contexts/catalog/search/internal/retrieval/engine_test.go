package retrieval_test

import (
	"context"
	"errors"
	"slices"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/config"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/retrieval"
	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
)

type fakeIndex struct {
	lexHits    []index.Hit
	vecHits    []index.Hit
	lexErr     error
	vecErr     error
	lexCalled  bool
	vecCalled  bool
	lastVector []float32
	lexSort    searchv1.SortBy
	lexFrom    int
	lexSize    int
}

func (f *fakeIndex) EnsureIndex(_ context.Context) error                { return nil }
func (f *fakeIndex) Ping(context.Context) error                         { return nil }
func (f *fakeIndex) Upsert(_ context.Context, _ index.ListingDoc) error { return nil }
func (f *fakeIndex) PartialUpdate(_ context.Context, _ string, _ map[string]interface{}) error {
	return nil
}
func (f *fakeIndex) Delete(_ context.Context, _ string, _ int64) error         { return nil }
func (f *fakeIndex) PurgeTombstones(context.Context, time.Time) (int64, error) { return 0, nil }
func (f *fakeIndex) UpdateStock(context.Context, string, int32, int64) error   { return nil }
func (f *fakeIndex) UpdateSales(context.Context, string, int64, int64) error   { return nil }
func (f *fakeIndex) UpdateRating(context.Context, string, float64, int64, int64) error {
	return nil
}

func (f *fakeIndex) Suggest(_ context.Context, _ string, _ int) ([]string, error) {
	return nil, nil
}

func (f *fakeIndex) Search(_ context.Context, _ string, _ map[string]string, _ string, _, _ int64, _ int32, sortBy searchv1.SortBy, from, size int) (index.SearchResult, error) {
	f.lexCalled = true
	f.lexSort, f.lexFrom, f.lexSize = sortBy, from, size
	if f.lexErr != nil {
		return index.SearchResult{}, f.lexErr
	}
	return index.SearchResult{
		Hits:  f.lexHits,
		Total: int64(len(f.lexHits)),
		Facets: index.Facets{
			Categories: []index.FacetBucket{{Key: "cat-1", Count: int64(len(f.lexHits))}},
		},
	}, nil
}

func (f *fakeIndex) SearchVector(_ context.Context, vector []float32, _ map[string]string, _ string, _, _ int64, _ int32, _ searchv1.SortBy, _, _ int) (index.SearchResult, error) {
	f.vecCalled = true
	f.lastVector = vector
	if f.vecErr != nil {
		return index.SearchResult{}, f.vecErr
	}
	return index.SearchResult{
		Hits:  f.vecHits,
		Total: int64(len(f.vecHits)),
		Facets: index.Facets{
			Categories: []index.FacetBucket{{Key: "cat-1", Count: int64(len(f.vecHits))}},
		},
	}, nil
}

func TestEngine_HybridConcurrentRetrievalAndFusion(t *testing.T) {
	idx := &fakeIndex{
		lexHits: []index.Hit{{ListingID: "item-1", Score: 5.0}, {ListingID: "item-2", Score: 3.0}},
		vecHits: []index.Hit{{ListingID: "item-2", Score: 0.95}, {ListingID: "item-3", Score: 0.85}},
	}
	embed := &retrieval.MockEmbedClient{Dim: 4}
	cfg := config.Retrieval{
		EnableHybridSearch: true,
		HybridRRFK:         60,
		HybridFusionWindow: 200,
		LexicalWeight:      1.0,
		SemanticWeight:     1.0,
	}

	engine := retrieval.NewEngine(idx, embed, nil, cfg)
	res, mode, _, err := engine.Execute(context.Background(), retrieval.SearchParams{
		Query:      "shoes",
		SearchMode: searchv1.SearchMode_SEARCH_MODE_HYBRID,
		From:       0,
		Size:       10,
	})
	if err != nil {
		t.Fatalf("Engine execute failed: %v", err)
	}
	if string(mode) != "hybrid" {
		t.Errorf("expected hybrid mode, got %q", mode)
	}
	if !idx.lexCalled || !idx.vecCalled {
		t.Errorf("expected both lexical and vector strategies to be called: lex=%v, vec=%v", idx.lexCalled, idx.vecCalled)
	}

	// item-2 appears in both, so it should rank 1st in RRF
	if len(res.Hits) != 3 {
		t.Fatalf("expected 3 fused hits, got %d", len(res.Hits))
	}
	if res.Hits[0].ListingID != "item-2" {
		t.Errorf("expected item-2 to be top ranked, got %s", res.Hits[0].ListingID)
	}
}

func TestEngine_FailOpenWhenEmbeddingFails(t *testing.T) {
	idx := &fakeIndex{
		lexHits: []index.Hit{{ListingID: "lex-item-1", Score: 5.0}},
	}
	embed := &retrieval.MockEmbedClient{Err: errors.New("modelserve 503 unavailable")}
	cfg := config.Retrieval{
		EnableHybridSearch: true,
		HybridRRFK:         60,
		HybridFusionWindow: 200,
	}

	engine := retrieval.NewEngine(idx, embed, nil, cfg)
	res, mode, _, err := engine.Execute(context.Background(), retrieval.SearchParams{
		Query:      "shoes",
		SearchMode: searchv1.SearchMode_SEARCH_MODE_HYBRID,
		From:       0,
		Size:       10,
	})
	if err != nil {
		t.Fatalf("expected fail-open success, got error: %v", err)
	}
	if string(mode) != "lexical" {
		t.Errorf("expected lexical mode, got %q", mode)
	}
	if len(res.Hits) != 1 || res.Hits[0].ListingID != "lex-item-1" {
		t.Errorf("expected fallback to lexical results, got: %+v", res.Hits)
	}
}

type countingEmbed struct {
	retrieval.MockEmbedClient
	calls int
}

func (c *countingEmbed) Embed(ctx context.Context, text string) ([]float32, error) {
	c.calls++
	return c.MockEmbedClient.Embed(ctx, text)
}

type stalledEmbed struct{ retrieval.MockEmbedClient }

func (s *stalledEmbed) Embed(ctx context.Context, text string) ([]float32, error) {
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(5 * time.Second):
		return s.MockEmbedClient.Embed(ctx, text)
	}
}

func TestEngine_SlowEmbeddingDegradesToLexical(t *testing.T) {
	idx := &fakeIndex{
		lexHits: []index.Hit{{ListingID: "lex-item", Score: 5}},
		vecHits: []index.Hit{{ListingID: "sem-item", Score: 0.95}},
	}
	engine := retrieval.NewEngine(idx, &stalledEmbed{}, nil, config.Retrieval{EnableHybridSearch: true, HybridFusionWindow: 200})
	started := time.Now()
	res, mode, _, err := engine.Execute(context.Background(), retrieval.SearchParams{
		Query: "shoes", SearchMode: searchv1.SearchMode_SEARCH_MODE_HYBRID, Size: 10,
	})
	if err != nil {
		t.Fatalf("Execute: %v", err)
	}
	if took := time.Since(started); took > 4*time.Second {
		t.Errorf("search took %v, want it to give up on the embedding", took)
	}
	if mode != retrieval.ModeLexical || len(res.Hits) != 1 || res.Hits[0].ListingID != "lex-item" {
		t.Errorf("mode = %q hits = %+v, want the lexical result", mode, res.Hits)
	}
}

type brokenReorder struct{}

func (brokenReorder) Rerank(_ context.Context, _ string, docs []retrieval.RerankDoc) ([]string, error) {
	ids := make([]string, len(docs))
	for i, d := range docs {
		ids[len(docs)-1-i] = d.ID
	}
	return ids, errors.New("rerank 500")
}

func TestEngine_RerankFailureKeepsRRFOrder(t *testing.T) {
	order := func(rerank retrieval.RerankClient) []string {
		idx := &fakeIndex{
			lexHits: []index.Hit{{ListingID: "a", Score: 5}, {ListingID: "b", Score: 3}},
			vecHits: []index.Hit{{ListingID: "b", Score: 0.95}, {ListingID: "c", Score: 0.9}},
		}
		engine := retrieval.NewEngine(idx, &retrieval.MockEmbedClient{Dim: 4}, rerank, config.Retrieval{
			EnableHybridSearch: true, EnableReranker: rerank != nil, HybridFusionWindow: 200,
		})
		res, _, _, err := engine.Execute(context.Background(), retrieval.SearchParams{
			Query: "shoes", SearchMode: searchv1.SearchMode_SEARCH_MODE_HYBRID, Size: 10,
		})
		if err != nil {
			t.Fatalf("Execute: %v", err)
		}
		var ids []string
		for _, h := range res.Hits {
			ids = append(ids, h.ListingID)
		}
		return ids
	}
	want, got := order(nil), order(brokenReorder{})
	if len(want) != 3 || !slices.Equal(got, want) {
		t.Errorf("order with a failing reranker = %v, want the RRF order %v", got, want)
	}
}

func TestEngine_DeepPaginationFallsBackToBM25(t *testing.T) {
	idx := &fakeIndex{
		lexHits: []index.Hit{{ListingID: "deep-item", Score: 1.0}},
	}
	embed := &countingEmbed{MockEmbedClient: retrieval.MockEmbedClient{Dim: 4}}
	cfg := config.Retrieval{
		EnableHybridSearch: true,
		HybridFusionWindow: 200,
	}

	engine := retrieval.NewEngine(idx, embed, nil, cfg)
	// From = 250 > HybridFusionWindow (200)
	res, _, _, err := engine.Execute(context.Background(), retrieval.SearchParams{
		Query:      "shoes",
		SearchMode: searchv1.SearchMode_SEARCH_MODE_HYBRID,
		From:       250,
		Size:       10,
	})
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if !idx.lexCalled {
		t.Errorf("expected lexical to be called")
	}
	if idx.vecCalled {
		t.Errorf("expected vector strategy to be skipped on deep pagination (>200)")
	}
	if embed.calls != 0 {
		t.Errorf("deep pagination embedded the query %d times", embed.calls)
	}
	if len(res.Hits) != 1 || res.Hits[0].ListingID != "deep-item" {
		t.Errorf("unexpected hits: %+v", res.Hits)
	}
}

func TestEngine_ExplicitLexicalMode(t *testing.T) {
	idx := &fakeIndex{
		lexHits: []index.Hit{{ListingID: "lex-only", Score: 2.0}},
	}
	embed := &countingEmbed{MockEmbedClient: retrieval.MockEmbedClient{Dim: 4}}
	cfg := config.Retrieval{EnableHybridSearch: true}

	engine := retrieval.NewEngine(idx, embed, nil, cfg)
	res, _, _, err := engine.Execute(context.Background(), retrieval.SearchParams{
		Query:      "shoes",
		SearchMode: searchv1.SearchMode_SEARCH_MODE_LEXICAL,
		From:       0,
		Size:       10,
	})
	if err != nil {
		t.Fatalf("Execute failed: %v", err)
	}
	if !idx.lexCalled || idx.vecCalled {
		t.Errorf("expected only lexical called, got lex=%v, vec=%v", idx.lexCalled, idx.vecCalled)
	}
	if embed.calls != 0 {
		t.Errorf("lexical mode embedded the query %d times", embed.calls)
	}
	if len(res.Hits) != 1 || res.Hits[0].ListingID != "lex-only" {
		t.Errorf("unexpected hits: %+v", res.Hits)
	}
}
