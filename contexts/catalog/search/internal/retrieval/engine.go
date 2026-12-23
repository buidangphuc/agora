package retrieval

import (
	"context"
	"log"
	"strings"

	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/config"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
)

// SearchParams contains all search query criteria and mode instructions.
type SearchParams struct {
	Query      string
	Filters    map[string]string
	CategoryID string
	MinPrice   int64
	MaxPrice   int64
	MinRating  int32
	SortBy     searchv1.SortBy
	SearchMode searchv1.SearchMode
	From       int
	Size       int
}

type Mode string

const (
	ModeLexical  Mode = "lexical"
	ModeSemantic Mode = "semantic"
	ModeHybrid   Mode = "hybrid"
)

// Engine coordinates multi-strategy retrieval, fail-open resiliency, and rank fusion.
type Engine struct {
	idx          index.Index
	embedClient  EmbedClient
	rerankClient RerankClient
	cfg          config.Retrieval
}

// NewEngine creates a new retrieval engine instance.
func NewEngine(idx index.Index, embedClient EmbedClient, rerankClient RerankClient, cfg config.Retrieval) *Engine {
	if cfg.HybridRRFK <= 0 {
		cfg.HybridRRFK = 60
	}
	if cfg.HybridFusionWindow <= 0 {
		cfg.HybridFusionWindow = 200
	}
	if cfg.LexicalWeight <= 0 {
		cfg.LexicalWeight = 1.0
	}
	if cfg.SemanticWeight <= 0 {
		cfg.SemanticWeight = 1.0
	}
	return &Engine{
		idx:          idx,
		embedClient:  embedClient,
		rerankClient: rerankClient,
		cfg:          cfg,
	}
}

// Execute runs the appropriate retrieval pipeline based on SearchMode and parameters.
func (e *Engine) Execute(ctx context.Context, params SearchParams) (index.SearchResult, Mode, bool, error) {
	switch e.route(params) {
	case ModeSemantic:
		res, mode, err := e.semantic(ctx, params)
		return res, mode, false, err
	case ModeHybrid:
		return e.hybrid(ctx, params)
	default:
		res, err := e.lexical(ctx, params, params.From, params.Size)
		return res, ModeLexical, false, err
	}
}

func (e *Engine) route(params SearchParams) Mode {
	mode := params.SearchMode
	if mode == searchv1.SearchMode_SEARCH_MODE_UNSPECIFIED {
		mode = searchv1.SearchMode_SEARCH_MODE_LEXICAL
		if e.cfg.EnableHybridSearch && e.embedClient != nil {
			mode = searchv1.SearchMode_SEARCH_MODE_HYBRID
		}
	}
	switch {
	case mode == searchv1.SearchMode_SEARCH_MODE_LEXICAL,
		strings.TrimSpace(params.Query) == "",
		params.SortBy == searchv1.SortBy_SORT_BY_BEST_SELLING:
		return ModeLexical
	case mode == searchv1.SearchMode_SEARCH_MODE_SEMANTIC:
		if e.embedClient == nil {
			return ModeLexical
		}
		return ModeSemantic
	// D8: RRF ranks by relevance and would destroy a key order, so an explicit
	// newest/price sort is served by the lexical leg with that sort and page.
	case isKeySort(params.SortBy):
		return ModeLexical
	// D8: Deep paging beyond fusion window falls back to BM25
	case params.From >= e.cfg.HybridFusionWindow:
		return ModeLexical
	}
	return ModeHybrid
}

func (e *Engine) lexical(ctx context.Context, params SearchParams, from, size int) (index.SearchResult, error) {
	return e.idx.Search(ctx, params.Query, params.Filters, params.CategoryID, params.MinPrice, params.MaxPrice, params.MinRating, params.SortBy, from, size)
}

func (e *Engine) vector(ctx context.Context, vec []float32, params SearchParams, from, size int) (index.SearchResult, error) {
	return e.idx.SearchVector(ctx, vec, params.Filters, params.CategoryID, params.MinPrice, params.MaxPrice, params.MinRating, params.SortBy, from, size)
}

func (e *Engine) semantic(ctx context.Context, params SearchParams) (index.SearchResult, Mode, error) {
	vec, err := e.embedClient.Embed(ctx, params.Query)
	if err != nil {
		log.Printf("[retrieval] semantic embed error: %v, falling back to lexical", err)
		res, fallbackErr := e.lexical(ctx, params, params.From, params.Size)
		return res, ModeLexical, fallbackErr
	}
	res, err := e.vector(ctx, vec, params, params.From, params.Size)
	if err != nil {
		log.Printf("[retrieval] search vector error: %v, falling back to lexical", err)
		res, fallbackErr := e.lexical(ctx, params, params.From, params.Size)
		return res, ModeLexical, fallbackErr
	}
	kept, dropped := e.applySemanticFloor(res, params.From)
	if dropped {
		kept.Facets = e.facetsFor(ctx, hitIDs(kept.Hits), params, kept.Facets)
	}
	return kept, ModeSemantic, nil
}

// semanticMinKNNScore converts the configured cosine-similarity floor to the
// score OpenSearch reports for a cosinesimil knn query (Lucene engine):
// score = (1 + cosine) / 2, in [0, 1]. A floor at or below -1 disables it.
func (e *Engine) semanticMinKNNScore() (float64, bool) {
	if e.cfg.SemanticMinScore <= -1 {
		return 0, false
	}
	return (1 + e.cfg.SemanticMinScore) / 2, true
}

// applySemanticFloor drops semantic hits whose cosine similarity is below the
// configured floor. Hits arrive sorted by score, so everything after the first
// miss is dropped too; total shrinks to what is left (offset + kept).
func (e *Engine) applySemanticFloor(res index.SearchResult, from int) (index.SearchResult, bool) {
	floor, on := e.semanticMinKNNScore()
	if !on {
		return res, false
	}
	kept := make([]index.Hit, 0, len(res.Hits))
	for _, h := range res.Hits {
		if h.Score >= floor {
			kept = append(kept, h)
		}
	}
	if len(kept) == len(res.Hits) {
		return res, false
	}
	res.Hits = kept
	res.Total = int64(from + len(kept))
	return res, true
}

// facetsFor aggregates facets over exactly the given candidate ids under the
// request's filters. An index without that capability, or a failed aggregation,
// keeps the fallback facets rather than failing the search.
func (e *Engine) facetsFor(ctx context.Context, ids []string, params SearchParams, fallback index.Facets) index.Facets {
	fc, ok := e.idx.(index.FacetCounter)
	if !ok || len(ids) == 0 {
		return fallback
	}
	f, err := fc.FacetsForIDs(ctx, ids, params.Filters)
	if err != nil {
		log.Printf("[retrieval] facets for fused candidates: %v, keeping leg facets", err)
		return fallback
	}
	if rc, ok := e.idx.(index.RatingFloorCounter); ok && params.MinRating > 0 {
		ratings, err := rc.RatingFloors(ctx, params.Filters, params.CategoryID, params.MinPrice, params.MaxPrice)
		if err != nil {
			log.Printf("[retrieval] rating floors: %v, keeping candidate ratings", err)
		} else {
			f.Ratings = ratings
		}
	}
	return f
}

func hitIDs(hits []index.Hit) []string {
	ids := make([]string, 0, len(hits))
	for _, h := range hits {
		ids = append(ids, h.ListingID)
	}
	return ids
}

// isKeySort reports whether sortBy orders by a document key rather than relevance.
func isKeySort(sortBy searchv1.SortBy) bool {
	switch sortBy {
	case searchv1.SortBy_SORT_BY_NEWEST, searchv1.SortBy_SORT_BY_PRICE_ASC, searchv1.SortBy_SORT_BY_PRICE_DESC:
		return true
	}
	return false
}
