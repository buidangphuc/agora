package retrieval_test

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/buidangphuc/agora/contexts/catalog/search/internal/config"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/index"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/retrieval"
	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
)

var (
	errTapeLex   = errors.New("lexical down")
	errTapeOther = errors.New("dependency down")
)

type tape struct {
	fakeIndex
	t      *testing.T
	params retrieval.SearchParams

	lex, sem           []index.Hit
	lexTotal           int64
	lexFail, semFail   error
	embedFail          error
	facetFail          error
	rerankFail         error
	rerankOrder        func([]string) []string
	mu                 sync.Mutex
	lexCalls, semCalls []string
}

func (f *tape) note(calls *[]string, format string, args ...any) {
	f.mu.Lock()
	defer f.mu.Unlock()
	*calls = append(*calls, fmt.Sprintf(format, args...))
}

func (f *tape) sameRequest(filters map[string]string, categoryID string, minPrice, maxPrice int64, minRating int32) {
	p := f.params
	if !maps.Equal(filters, p.Filters) || categoryID != p.CategoryID || minPrice != p.MinPrice || maxPrice != p.MaxPrice || minRating != p.MinRating {
		f.t.Errorf("request changed on the way: %v %q %d %d %d", filters, categoryID, minPrice, maxPrice, minRating)
	}
}

func tapeFacets(name string) index.Facets {
	return index.Facets{Categories: []index.FacetBucket{{Key: name}}}
}

func (f *tape) Search(_ context.Context, query string, filters map[string]string, categoryID string, minPrice, maxPrice int64, minRating int32, sortBy searchv1.SortBy, from, size int) (index.SearchResult, error) {
	f.sameRequest(filters, categoryID, minPrice, maxPrice, minRating)
	if query != f.params.Query {
		f.t.Errorf("query = %q", query)
	}
	f.note(&f.lexCalls, "search sort=%d %d+%d", sortBy, from, size)
	return index.SearchResult{Hits: f.lex, Total: f.lexTotal, Facets: tapeFacets("lex")}, f.lexFail
}

func (f *tape) SearchVector(ctx context.Context, vector []float32, filters map[string]string, categoryID string, minPrice, maxPrice int64, minRating int32, sortBy searchv1.SortBy, from, size int) (index.SearchResult, error) {
	f.sameRequest(filters, categoryID, minPrice, maxPrice, minRating)
	_, bounded := ctx.Deadline()
	f.note(&f.semCalls, "vector%v sort=%d %d+%d bounded=%v", vector, sortBy, from, size, bounded)
	return index.SearchResult{Hits: f.sem, Total: 99, Facets: tapeFacets("sem")}, f.semFail
}

func (f *tape) FacetsForIDs(_ context.Context, ids []string, filters map[string]string) (index.Facets, error) {
	if !maps.Equal(filters, f.params.Filters) {
		f.t.Errorf("facet filters = %v", filters)
	}
	f.note(&f.semCalls, "facets %s", strings.Join(ids, ","))
	return tapeFacets("ids"), f.facetFail
}

func (f *tape) Embed(ctx context.Context, text string) ([]float32, error) {
	deadline, bounded := ctx.Deadline()
	if bounded && time.Until(deadline) > 1500*time.Millisecond {
		f.t.Errorf("embed deadline is %v away", time.Until(deadline))
	}
	f.note(&f.semCalls, "embed %s bounded=%v", text, bounded)
	return []float32{7}, f.embedFail
}

func (f *tape) EmbedBatch(context.Context, []string) ([][]float32, error) {
	return nil, errors.New("not used")
}

func (f *tape) Rerank(_ context.Context, query string, docs []retrieval.RerankDoc) ([]string, error) {
	ids := make([]string, 0, len(docs))
	for _, d := range docs {
		if d.Text != "text "+d.ID {
			f.t.Errorf("rerank text of %s = %q", d.ID, d.Text)
		}
		ids = append(ids, d.ID)
	}
	f.note(&f.semCalls, "rerank %s %s", query, strings.Join(ids, ","))
	if f.rerankOrder != nil {
		ids = f.rerankOrder(ids)
	}
	return ids, f.rerankFail
}

func tapeHits(score float64, ids ...string) []index.Hit {
	hits := make([]index.Hit, 0, len(ids))
	for i, id := range ids {
		stock := int32(len(id))
		hits = append(hits, index.Hit{
			ListingID: id, Score: score - float64(i)/100, Stock: &stock, Text: "text " + id,
			SoldCount: 3, RatingAvg: 4.5, ReviewCount: 2, SellerID: "seller " + id,
		})
	}
	return hits
}

func tapeOutcome(res index.SearchResult, mode retrieval.Mode, reranked bool, err error) string {
	ids := make([]string, 0, len(res.Hits))
	for _, h := range res.Hits {
		ids = append(ids, h.ListingID)
	}
	facets := "none"
	if len(res.Facets.Categories) > 0 {
		facets = res.Facets.Categories[0].Key
	}
	return fmt.Sprintf("%s reranked=%v hits=%s total=%d facets=%s err=%v", mode, reranked, strings.Join(ids, ","), res.Total, facets, err)
}

func reversed(ids []string) []string {
	out := make([]string, 0, len(ids))
	for i := len(ids) - 1; i >= 0; i-- {
		out = append(out, ids[i])
	}
	return out
}

func numbered(prefix string, n int) []string {
	ids := make([]string, 0, n)
	for i := range n {
		ids = append(ids, fmt.Sprintf("%s%d", prefix, i))
	}
	return ids
}

func TestExecuteTape(t *testing.T) {
	const (
		unspecified = searchv1.SearchMode_SEARCH_MODE_UNSPECIFIED
		lexical     = searchv1.SearchMode_SEARCH_MODE_LEXICAL
		semantic    = searchv1.SearchMode_SEARCH_MODE_SEMANTIC
		hybrid      = searchv1.SearchMode_SEARCH_MODE_HYBRID
		newest      = searchv1.SortBy_SORT_BY_NEWEST
		bestSelling = searchv1.SortBy_SORT_BY_BEST_SELLING
	)
	const (
		embedHybrid    = "embed shoes bounded=true"
		vectorHybrid   = "vector[7] sort=0 0+200 bounded=false"
		embedSemantic  = "embed shoes bounded=false"
		vectorSemantic = "vector[7] sort=0 0+2 bounded=false"
		page           = "search sort=0 0+2"
		pool           = "search sort=0 0+200"
	)
	cases := []struct {
		name    string
		mode    searchv1.SearchMode
		query   string
		sortBy  searchv1.SortBy
		from    int
		size    int
		noEmbed bool
		noModel bool
		disable bool
		set     func(*tape)
		wantLex []string
		wantSem []string
		want    string
	}{
		{
			name: "lexical request", mode: lexical, wantLex: []string{page},
			want: "lexical reranked=false hits=a,b total=2 facets=lex err=<nil>",
		},
		{
			name: "lexical failure keeps the index answer", mode: lexical, set: func(f *tape) { f.lexFail = errTapeLex },
			wantLex: []string{page},
			want:    "lexical reranked=false hits=a,b total=2 facets=lex err=lexical down",
		},
		{
			name: "blank query beats the semantic mode", mode: semantic, query: "  ", wantLex: []string{page},
			want: "lexical reranked=false hits=a,b total=2 facets=lex err=<nil>",
		},
		{
			name: "best selling beats the semantic mode", mode: semantic, sortBy: bestSelling,
			wantLex: []string{fmt.Sprintf("search sort=%d 0+2", bestSelling)},
			want:    "lexical reranked=false hits=a,b total=2 facets=lex err=<nil>",
		},
		{
			name: "unspecified mode with hybrid disabled", mode: unspecified, disable: true, wantLex: []string{page},
			want: "lexical reranked=false hits=a,b total=2 facets=lex err=<nil>",
		},
		{
			name: "semantic request", mode: semantic, wantSem: []string{embedSemantic, vectorSemantic},
			want: "semantic reranked=false hits=b,c total=99 facets=sem err=<nil>",
		},
		{
			name: "semantic request keeps a key sort", mode: semantic, sortBy: newest,
			wantSem: []string{embedSemantic, fmt.Sprintf("vector[7] sort=%d 0+2 bounded=false", newest)},
			want:    "semantic reranked=false hits=b,c total=99 facets=sem err=<nil>",
		},
		{
			name: "semantic request keeps a deep page", mode: semantic, from: 200,
			wantSem: []string{embedSemantic, "vector[7] sort=0 200+2 bounded=false"},
			want:    "semantic reranked=false hits=b,c total=99 facets=sem err=<nil>",
		},
		{
			name: "semantic floor recounts total and facets", mode: semantic, from: 4,
			set:     func(f *tape) { f.sem = append(tapeHits(0.9, "b"), tapeHits(0.1, "c")...) },
			wantSem: []string{embedSemantic, "vector[7] sort=0 4+2 bounded=false", "facets b"},
			want:    "semantic reranked=false hits=b total=5 facets=ids err=<nil>",
		},
		{
			name: "semantic request with nothing above the floor", mode: semantic,
			set:     func(f *tape) { f.sem = tapeHits(0.1, "c") },
			wantSem: []string{embedSemantic, vectorSemantic},
			want:    "semantic reranked=false hits= total=0 facets=sem err=<nil>",
		},
		{
			name: "semantic request without an embed client", mode: semantic, noEmbed: true, wantLex: []string{page},
			want: "lexical reranked=false hits=a,b total=2 facets=lex err=<nil>",
		},
		{
			name: "semantic embed failure", mode: semantic, set: func(f *tape) { f.embedFail = errTapeOther },
			wantLex: []string{page}, wantSem: []string{embedSemantic},
			want: "lexical reranked=false hits=a,b total=2 facets=lex err=<nil>",
		},
		{
			name: "semantic vector failure, then lexical failure", mode: semantic,
			set:     func(f *tape) { f.semFail, f.lexFail = errTapeOther, errTapeLex },
			wantLex: []string{page}, wantSem: []string{embedSemantic, vectorSemantic},
			want: "lexical reranked=false hits=a,b total=2 facets=lex err=lexical down",
		},
		{
			name: "hybrid with a key sort", mode: hybrid, sortBy: newest,
			wantLex: []string{fmt.Sprintf("search sort=%d 0+2", newest)},
			want:    "lexical reranked=false hits=a,b total=2 facets=lex err=<nil>",
		},
		{
			name: "hybrid at the fusion window", mode: hybrid, from: 200, wantLex: []string{"search sort=0 200+2"},
			want: "lexical reranked=false hits=a,b total=2 facets=lex err=<nil>",
		},
		{
			name: "hybrid pool is capped at the fusion window", mode: hybrid, from: 199, size: 20,
			wantLex: []string{"search sort=0 0+200"},
			wantSem: []string{embedHybrid, "vector[7] sort=0 0+200 bounded=false", "rerank shoes b,a,c", "facets b,a,c"},
			want:    "hybrid reranked=false hits= total=3 facets=ids err=<nil>",
		},
		{
			name: "hybrid pool does not follow the page", mode: hybrid, from: 60, size: 20,
			wantLex: []string{"search sort=0 0+200"},
			wantSem: []string{embedHybrid, "vector[7] sort=0 0+200 bounded=false", "rerank shoes b,a,c", "facets b,a,c"},
			want:    "hybrid reranked=false hits= total=3 facets=ids err=<nil>",
		},
		{
			name: "hybrid fuses both legs", mode: hybrid, wantLex: []string{pool},
			wantSem: []string{embedHybrid, vectorHybrid, "rerank shoes b,a,c", "facets b,a,c"},
			want:    "hybrid reranked=false hits=b,a total=3 facets=ids err=<nil>",
		},
		{
			name: "unspecified mode resolves to hybrid", mode: unspecified, from: 2, wantLex: []string{pool},
			wantSem: []string{embedHybrid, vectorHybrid, "rerank shoes b,a,c", "facets b,a,c"},
			want:    "hybrid reranked=false hits=c total=3 facets=ids err=<nil>",
		},
		{
			name: "unknown mode runs as hybrid", mode: searchv1.SearchMode(42), wantLex: []string{pool},
			wantSem: []string{embedHybrid, vectorHybrid, "rerank shoes b,a,c", "facets b,a,c"},
			want:    "hybrid reranked=false hits=b,a total=3 facets=ids err=<nil>",
		},
		{
			name: "same set on both legs keeps the lexical facets", mode: hybrid,
			set:     func(f *tape) { f.sem = tapeHits(0.9, "b", "a") },
			wantLex: []string{pool}, wantSem: []string{embedHybrid, vectorHybrid, "rerank shoes a,b"},
			want: "hybrid reranked=false hits=a,b total=2 facets=lex err=<nil>",
		},
		{
			name: "a larger lexical total wins and recounts facets", mode: hybrid,
			set:     func(f *tape) { f.sem, f.lexTotal = tapeHits(0.9, "b", "a"), 70 },
			wantLex: []string{pool}, wantSem: []string{embedHybrid, vectorHybrid, "rerank shoes a,b", "facets a,b"},
			want: "hybrid reranked=false hits=a,b total=70 facets=ids err=<nil>",
		},
		{
			name: "facet failure keeps the lexical facets", mode: hybrid,
			set:     func(f *tape) { f.facetFail = errTapeOther },
			wantLex: []string{pool}, wantSem: []string{embedHybrid, vectorHybrid, "rerank shoes b,a,c", "facets b,a,c"},
			want: "hybrid reranked=false hits=b,a total=3 facets=lex err=<nil>",
		},
		{
			name: "rerank changes the order", mode: hybrid, set: func(f *tape) { f.rerankOrder = reversed },
			wantLex: []string{pool}, wantSem: []string{embedHybrid, vectorHybrid, "rerank shoes b,a,c", "facets c,a,b"},
			want: "hybrid reranked=true hits=c,a total=3 facets=ids err=<nil>",
		},
		{
			name: "rerank failure keeps the fused order", mode: hybrid,
			set:     func(f *tape) { f.rerankOrder, f.rerankFail = reversed, errTapeOther },
			wantLex: []string{pool}, wantSem: []string{embedHybrid, vectorHybrid, "rerank shoes b,a,c", "facets b,a,c"},
			want: "hybrid reranked=false hits=b,a total=3 facets=ids err=<nil>",
		},
		{
			name: "short rerank answer is ignored", mode: hybrid,
			set:     func(f *tape) { f.rerankOrder = func(ids []string) []string { return ids[1:] } },
			wantLex: []string{pool}, wantSem: []string{embedHybrid, vectorHybrid, "rerank shoes b,a,c", "facets b,a,c"},
			want: "hybrid reranked=false hits=b,a total=3 facets=ids err=<nil>",
		},
		{
			name: "rerank answer with an unknown id drops the replaced one", mode: hybrid,
			set:     func(f *tape) { f.rerankOrder = func(ids []string) []string { return []string{"zz", ids[1], ids[2]} } },
			wantLex: []string{pool}, wantSem: []string{embedHybrid, vectorHybrid, "rerank shoes b,a,c", "facets a,c"},
			want: "hybrid reranked=true hits=a,c total=2 facets=ids err=<nil>",
		},
		{
			name: "rerank sees the first twenty only", mode: hybrid, from: 18, size: 4,
			set: func(f *tape) {
				f.lex, f.lexTotal = tapeHits(9, numbered("n", 22)...), 22
				f.sem, f.rerankOrder = f.lex, reversed
			},
			wantLex: []string{pool},
			wantSem: []string{embedHybrid, vectorHybrid, "rerank shoes " + strings.Join(numbered("n", 20), ",")},
			want:    "hybrid reranked=true hits=n1,n0,n20,n21 total=22 facets=lex err=<nil>",
		},
		{
			name: "no rerank client", mode: hybrid, noModel: true, wantLex: []string{pool},
			wantSem: []string{embedHybrid, vectorHybrid, "facets b,a,c"},
			want:    "hybrid reranked=false hits=b,a total=3 facets=ids err=<nil>",
		},
		{
			name: "hybrid without an embed client", mode: hybrid, noEmbed: true, wantLex: []string{pool},
			want: "lexical reranked=false hits=a,b total=2 facets=lex err=<nil>",
		},
		{
			name: "hybrid embed failure", mode: hybrid, from: 1, set: func(f *tape) { f.embedFail = errTapeOther },
			wantLex: []string{pool}, wantSem: []string{embedHybrid},
			want: "lexical reranked=false hits=b total=2 facets=lex err=<nil>",
		},
		{
			name: "hybrid vector failure", mode: hybrid, set: func(f *tape) { f.semFail = errTapeOther },
			wantLex: []string{pool}, wantSem: []string{embedHybrid, vectorHybrid},
			want: "lexical reranked=false hits=a,b total=2 facets=lex err=<nil>",
		},
		{
			name: "hybrid with both legs down", mode: hybrid,
			set:     func(f *tape) { f.semFail, f.lexFail = errTapeOther, errTapeLex },
			wantLex: []string{pool}, wantSem: []string{embedHybrid, vectorHybrid},
			want: "lexical reranked=false hits= total=0 facets=none err=lexical down",
		},
		{
			name: "hybrid with nothing above the floor", mode: hybrid, set: func(f *tape) { f.sem = tapeHits(0.1, "c") },
			wantLex: []string{pool}, wantSem: []string{embedHybrid, vectorHybrid},
			want: "lexical reranked=false hits=a,b total=2 facets=lex err=<nil>",
		},
		{
			name: "lexical leg down, semantic answers", mode: hybrid, from: 1,
			set:     func(f *tape) { f.lexFail = errTapeLex },
			wantLex: []string{pool}, wantSem: []string{embedHybrid, vectorHybrid},
			want: "semantic reranked=false hits=c total=99 facets=sem err=<nil>",
		},
		{
			name: "lexical leg down, semantic partly below the floor", mode: hybrid,
			set: func(f *tape) {
				f.lexFail, f.sem = errTapeLex, append(tapeHits(0.9, "b"), tapeHits(0.1, "c")...)
			},
			wantLex: []string{pool}, wantSem: []string{embedHybrid, vectorHybrid, "facets b"},
			want: "semantic reranked=false hits=b total=1 facets=ids err=<nil>",
		},
		{
			name: "lexical leg down, semantic entirely below the floor", mode: hybrid,
			set:     func(f *tape) { f.lexFail, f.sem = errTapeLex, tapeHits(0.1, "c") },
			wantLex: []string{pool}, wantSem: []string{embedHybrid, vectorHybrid},
			want: "semantic reranked=false hits= total=0 facets=sem err=<nil>",
		},
		{
			name: "lexical matched nothing, semantic answers", mode: hybrid,
			set:     func(f *tape) { f.lex, f.lexTotal = nil, 0 },
			wantLex: []string{pool}, wantSem: []string{embedHybrid, vectorHybrid},
			want: "semantic reranked=false hits=b,c total=99 facets=sem err=<nil>",
		},
		{
			name: "neither leg matched", mode: hybrid,
			set:     func(f *tape) { f.lex, f.sem, f.lexTotal = nil, nil, 0 },
			wantLex: []string{pool}, wantSem: []string{embedHybrid, vectorHybrid},
			want: "lexical reranked=false hits= total=0 facets=lex err=<nil>",
		},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			f := &tape{t: t, lex: tapeHits(9, "a", "b"), sem: tapeHits(0.9, "b", "c"), lexTotal: 2}
			f.params = retrieval.SearchParams{
				Query: "shoes", Filters: map[string]string{"seller_id": "s1"}, CategoryID: "cat", MinPrice: 1, MaxPrice: 9, MinRating: 4,
				SortBy: c.sortBy, SearchMode: c.mode, From: c.from, Size: 2,
			}
			if c.query != "" {
				f.params.Query = c.query
			}
			if c.size != 0 {
				f.params.Size = c.size
			}
			if c.set != nil {
				c.set(f)
			}
			var embed retrieval.EmbedClient
			if !c.noEmbed {
				embed = f
			}
			var rerank retrieval.RerankClient
			if !c.noModel {
				rerank = f
			}
			cfg := attributionCfg(true)
			cfg.EnableHybridSearch = !c.disable
			cfg.SemanticMinScore = 0

			got := tapeOutcome(retrieval.NewEngine(f, embed, rerank, cfg).Execute(context.Background(), f.params))
			if got != c.want {
				t.Errorf("outcome\n got %s\nwant %s", got, c.want)
			}
			if g, w := strings.Join(f.lexCalls, "; "), strings.Join(c.wantLex, "; "); g != w {
				t.Errorf("lexical calls\n got %s\nwant %s", g, w)
			}
			if g, w := strings.Join(f.semCalls, "; "), strings.Join(c.wantSem, "; "); g != w {
				t.Errorf("other calls\n got %s\nwant %s", g, w)
			}
		})
	}
}

func TestExecuteTapeKeepsHitFields(t *testing.T) {
	f := &tape{t: t, lex: tapeHits(9, "a"), sem: tapeHits(0.9, "a"), lexTotal: 1}
	f.params = retrieval.SearchParams{Query: "shoes", SearchMode: searchv1.SearchMode_SEARCH_MODE_HYBRID, Size: 2}
	res, _, _, err := retrieval.NewEngine(f, f, nil, config.Retrieval{}).Execute(context.Background(), f.params)
	if err != nil || len(res.Hits) != 1 {
		t.Fatalf("hits = %v, err = %v", res.Hits, err)
	}
	h := res.Hits[0]
	if h.Stock == nil || *h.Stock != 1 || h.SoldCount != 3 || h.RatingAvg != 4.5 || h.ReviewCount != 2 || h.SellerID != "seller a" || h.Text != "" {
		t.Errorf("hit = %+v", h)
	}
}
