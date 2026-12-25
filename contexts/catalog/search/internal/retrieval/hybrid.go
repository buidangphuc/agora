package retrieval

import (
	"context"
	"log"
	"sync"
	"time"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
)

const (
	maxRerankDocs      = 20
	hybridEmbedTimeout = 1500 * time.Millisecond
)

type leg struct {
	res     index.SearchResult
	floored bool
	err     error
}

func (e *Engine) hybrid(ctx context.Context, params SearchParams) (index.SearchResult, Mode, bool, error) {
	lex, sem := e.retrieveLegs(ctx, params)

	mode := chooseLegs(lex, sem)
	switch mode {
	case ModeLexical:
		res, err := lexicalPage(lex, params)
		return res, mode, false, err
	case ModeSemantic:
		return e.semanticPage(ctx, sem, params), mode, false, nil
	}

	candidates := e.readable(e.fuse(lex.res.Hits, sem.res.Hits), lex.res.Total)
	fused, reranked := e.rerank(ctx, params.Query, candidates)
	total, facets := e.fusedTotals(ctx, params, fused, lex.res)
	return index.SearchResult{
		Hits:   candidateHits(paginateCandidates(fused, params.From, params.Size)),
		Total:  total,
		Facets: facets,
	}, mode, reranked, nil
}

func (e *Engine) retrieveLegs(ctx context.Context, params SearchParams) (lex, sem leg) {
	pool := e.cfg.HybridFusionWindow

	var wg sync.WaitGroup
	wg.Add(2)
	go func() {
		defer wg.Done()
		lex.res, lex.err = e.lexical(ctx, params, 0, pool)
	}()
	go func() {
		defer wg.Done()
		sem = e.semanticLeg(ctx, params, pool)
	}()
	wg.Wait()
	return lex, sem
}

func (e *Engine) semanticLeg(ctx context.Context, params SearchParams, pool int) leg {
	if e.embedClient == nil {
		return leg{err: context.Canceled}
	}
	// Bound semantic embedding to max 1.5s timeout for fast fail-open
	embedCtx, cancel := context.WithTimeout(ctx, hybridEmbedTimeout)
	defer cancel()

	vec, err := e.embedClient.Embed(embedCtx, params.Query)
	if err != nil {
		return leg{err: err}
	}
	res, err := e.vector(ctx, vec, params, 0, pool)
	if err != nil {
		return leg{err: err}
	}
	kept, floored := e.applySemanticFloor(res, 0)
	return leg{res: kept, floored: floored}
}

func chooseLegs(lex, sem leg) Mode {
	switch {
	// Semantic failed: fail open cleanly to lexical (D2), which also reports the
	// lexical error when both legs are down.
	case sem.err != nil:
		return ModeLexical
	// Semantic succeeded but nothing is above the similarity floor: the lexical
	// leg alone answers, and it is not a degradation.
	case lex.err == nil && len(sem.res.Hits) == 0:
		return ModeLexical
	// Lexical failed or matched nothing: the semantic candidates (already above
	// the floor) answer. Zero candidates means zero hits.
	case lex.err != nil || len(lex.res.Hits) == 0:
		return ModeSemantic
	}
	return ModeHybrid
}

func lexicalPage(lex leg, params SearchParams) (index.SearchResult, error) {
	if lex.err != nil {
		return index.SearchResult{}, lex.err
	}
	return index.SearchResult{
		Hits:   paginateHits(lex.res.Hits, params.From, params.Size),
		Total:  lex.res.Total,
		Facets: lex.res.Facets,
	}, nil
}

func (e *Engine) semanticPage(ctx context.Context, sem leg, params SearchParams) index.SearchResult {
	facets := sem.res.Facets
	if sem.floored {
		facets = e.facetsFor(ctx, hitIDs(sem.res.Hits), params, facets)
	}
	return index.SearchResult{
		Hits:   paginateHits(sem.res.Hits, params.From, params.Size),
		Total:  sem.res.Total,
		Facets: facets,
	}
}

func (e *Engine) fuse(lexHits, semHits []index.Hit) []Candidate {
	return RRF(map[string][]Candidate{
		"lexical":  toCandidates(lexHits, "lexical"),
		"semantic": toCandidates(semHits, "semantic"),
	}, e.cfg.HybridRRFK, map[string]float64{
		"lexical":  e.cfg.LexicalWeight,
		"semantic": e.cfg.SemanticWeight,
	})
}

func (e *Engine) readable(fused []Candidate, lexTotal int64) []Candidate {
	if lexTotal > int64(e.cfg.HybridFusionWindow) {
		return fused
	}
	return fused[:min(len(fused), e.cfg.HybridFusionWindow)]
}

func (e *Engine) rerank(ctx context.Context, query string, fused []Candidate) ([]Candidate, bool) {
	if !e.cfg.EnableReranker || e.rerankClient == nil || len(fused) == 0 {
		return fused, false
	}
	docs := make([]RerankDoc, min(len(fused), maxRerankDocs))
	for i := range docs {
		docs[i] = RerankDoc{ID: fused[i].ListingID, Text: fused[i].Text}
	}
	ids, err := e.rerankClient.Rerank(ctx, query, docs)
	if err != nil {
		log.Printf("[retrieval] rerank error: %v, keeping RRF order", err)
		return fused, false
	}
	if len(ids) != len(docs) {
		return fused, false
	}
	return reorder(fused, ids)
}

func reorder(fused []Candidate, ids []string) ([]Candidate, bool) {
	byID := make(map[string]Candidate, len(fused))
	for _, c := range fused {
		byID[c.ListingID] = c
	}
	reranked := make([]Candidate, 0, len(fused))
	changed := false
	for i, id := range ids {
		if id != fused[i].ListingID {
			changed = true
		}
		if c, ok := byID[id]; ok {
			c.Strategy = "reranked"
			reranked = append(reranked, c)
		}
	}
	return append(reranked, fused[len(ids):]...), changed
}

// fusedTotals describes the fused candidate set the hits come from: the
// semantic leg's own total is k (always a full page of neighbours), so it must
// not inflate the total. When the fused set is exactly the lexical set the
// lexical facets are already right; otherwise they are re-aggregated over the
// fused ids under the same filters.
func (e *Engine) fusedTotals(ctx context.Context, params SearchParams, fused []Candidate, lex index.SearchResult) (int64, index.Facets) {
	total := lex.Total
	if total <= int64(e.cfg.HybridFusionWindow) {
		total = max(total, int64(len(fused)))
	}
	if sameSet(fused, lex.Hits) && lex.Total <= int64(len(lex.Hits)) {
		return total, lex.Facets
	}
	return total, e.facetsFor(ctx, candidateIDs(fused), params, lex.Facets)
}

func candidateHits(cands []Candidate) []index.Hit {
	hits := make([]index.Hit, 0, len(cands))
	for _, c := range cands {
		hits = append(hits, index.Hit{ListingID: c.ListingID, Score: c.Score, Stock: c.Stock, SoldCount: c.SoldCount, RatingAvg: c.RatingAvg, ReviewCount: c.ReviewCount, SellerID: c.SellerID})
	}
	return hits
}

func candidateIDs(cs []Candidate) []string {
	ids := make([]string, 0, len(cs))
	for _, c := range cs {
		ids = append(ids, c.ListingID)
	}
	return ids
}

// sameSet reports whether the fused candidates are exactly the given hits.
func sameSet(fused []Candidate, hits []index.Hit) bool {
	if len(fused) != len(hits) {
		return false
	}
	in := make(map[string]struct{}, len(hits))
	for _, h := range hits {
		in[h.ListingID] = struct{}{}
	}
	for _, c := range fused {
		if _, ok := in[c.ListingID]; !ok {
			return false
		}
	}
	return true
}

func toCandidates(hits []index.Hit, strategy string) []Candidate {
	cands := make([]Candidate, 0, len(hits))
	for i, h := range hits {
		cands = append(cands, Candidate{
			ListingID: h.ListingID,
			Score:     h.Score,
			Rank:      i + 1,
			Strategy:  strategy,
			Stock:     h.Stock,
			Text:      h.Text,

			SoldCount:   h.SoldCount,
			RatingAvg:   h.RatingAvg,
			ReviewCount: h.ReviewCount,
			SellerID:    h.SellerID,
		})
	}
	return cands
}

func paginateHits(hits []index.Hit, from, size int) []index.Hit {
	if from >= len(hits) {
		return []index.Hit{}
	}
	end := from + size
	if end > len(hits) {
		end = len(hits)
	}
	return hits[from:end]
}

func paginateCandidates(cands []Candidate, from, size int) []Candidate {
	if from >= len(cands) {
		return []Candidate{}
	}
	end := from + size
	if end > len(cands) {
		end = len(cands)
	}
	return cands[from:end]
}
