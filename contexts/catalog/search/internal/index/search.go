package index

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strings"

	"github.com/opensearch-project/opensearch-go/v2/opensearchapi"

	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
)

type osSource struct {
	ListingDoc
	SoldCount   int64   `json:"sold_count"`
	RatingAvg   float64 `json:"rating_avg"`
	ReviewCount int64   `json:"review_count"`
}

type osSearchResponse struct {
	Hits struct {
		Total struct {
			Value int64 `json:"value"`
		} `json:"total"`
		Hits []struct {
			ID     string   `json:"_id"`
			Score  float64  `json:"_score"`
			Source osSource `json:"_source"`
		} `json:"hits"`
	} `json:"hits"`
	Aggregations osAggregations `json:"aggregations"`
}

func multiMatch(query string, fields ...string) map[string]any {
	return map[string]any{"multi_match": map[string]any{"query": query, "fields": fields}}
}

// Search runs a free-text query (title^2 + description, as written and folded
// without accents, scores added) with structured filters (category, price range, terms) and sorting, paginated by from/size.
func (o *OpenSearchIndex) Search(
	ctx context.Context,
	query string,
	filters map[string]string,
	categoryID string,
	minPrice, maxPrice int64,
	minRating int32,
	sortBy searchv1.SortBy,
	from, size int,
) (SearchResult, error) {
	must := map[string]any{"match_all": map[string]any{}}
	if strings.TrimSpace(query) != "" {
		must = map[string]any{
			"bool": map[string]any{
				"minimum_should_match": 1,
				"should": []any{
					multiMatch(query, "title^2", "description"),
					multiMatch(query, "title.folded", "description.folded^0.5"),
				},
			},
		}
	}
	filterClauses := buildFilterClauses(filters, categoryID, minPrice, maxPrice, minRating)
	var ratingScope map[string]any
	if minRating > 0 {
		ratingScope = map[string]any{"bool": map[string]any{
			"must":   must,
			"filter": buildFilterClauses(filters, categoryID, minPrice, maxPrice, 0),
		}}
	}

	body := map[string]any{
		"_source": map[string]any{"excludes": []string{"embedding"}},
		"from":    from,
		"size":    size,
		"query": map[string]any{
			"bool": map[string]any{
				"must":   must,
				"filter": filterClauses,
			},
		},
		// Facet aggregations over the SAME filtered set as the hits (F2).
		"aggs": facetAggsScoped(filters, ratingScope),
	}

	if sort := sortClause(sortBy); sort != nil {
		body["sort"] = sort
	}

	var parsed osSearchResponse
	if err := o.doSearch(ctx, body, &parsed); err != nil {
		return SearchResult{}, err
	}
	hits := make([]Hit, 0, len(parsed.Hits.Hits))
	for _, h := range parsed.Hits.Hits {
		hits = append(hits, Hit{ListingID: h.Source.ID, Score: h.Score, Stock: h.Source.Stock, Text: h.Source.RerankText(), SoldCount: h.Source.SoldCount, RatingAvg: h.Source.RatingAvg, ReviewCount: h.Source.ReviewCount, SellerID: h.Source.SellerID})
	}
	return SearchResult{
		Hits:   hits,
		Total:  parsed.Hits.Total.Value,
		Facets: parseFacets(parsed.Aggregations),
	}, nil
}

// SearchVector runs dense k-NN vector search with structured filters.
func (o *OpenSearchIndex) SearchVector(
	ctx context.Context,
	vector []float32,
	filters map[string]string,
	categoryID string,
	minPrice, maxPrice int64,
	minRating int32,
	sortBy searchv1.SortBy,
	from, size int,
) (SearchResult, error) {
	if len(vector) == 0 {
		return SearchResult{Facets: parseFacets(osAggregations{})}, nil
	}

	filterClauses := buildFilterClauses(filters, categoryID, minPrice, maxPrice, minRating)
	var ratingScope map[string]any
	if minRating > 0 {
		ratingScope = map[string]any{"bool": map[string]any{
			"filter": buildFilterClauses(filters, categoryID, minPrice, maxPrice, 0),
		}}
	}

	k := from + size
	if k <= 0 {
		k = 10
	}

	knnClause := map[string]any{
		"vector": vector,
		"k":      k,
	}
	if len(filterClauses) > 0 {
		knnClause["filter"] = map[string]any{
			"bool": map[string]any{
				"filter": filterClauses,
			},
		}
	}

	body := map[string]any{
		"_source": map[string]any{"excludes": []string{"embedding"}},
		"from":    from,
		"size":    size,
		"query": map[string]any{
			"knn": map[string]any{
				"embedding": knnClause,
			},
		},
		"aggs": facetAggsScoped(filters, ratingScope),
	}

	if sort := sortClause(sortBy); sort != nil {
		body["sort"] = sort
	}

	var parsed osSearchResponse
	if err := o.doSearch(ctx, body, &parsed); err != nil {
		return SearchResult{}, err
	}
	hits := make([]Hit, 0, len(parsed.Hits.Hits))
	for _, h := range parsed.Hits.Hits {
		hits = append(hits, Hit{ListingID: h.Source.ID, Score: h.Score, Stock: h.Source.Stock, Text: h.Source.RerankText(), SoldCount: h.Source.SoldCount, RatingAvg: h.Source.RatingAvg, ReviewCount: h.Source.ReviewCount, SellerID: h.Source.SellerID})
	}
	return SearchResult{
		Hits:   hits,
		Total:  parsed.Hits.Total.Value,
		Facets: parseFacets(parsed.Aggregations),
	}, nil
}

// Suggest returns type-ahead completions of listing titles for a prefix, using
// the search_as_you_type subfields (bool_prefix).
func (o *OpenSearchIndex) Suggest(ctx context.Context, prefix string, limit int) ([]string, error) {
	if strings.TrimSpace(prefix) == "" {
		return []string{}, nil
	}
	body := map[string]any{
		"size":    limit,
		"_source": []string{"title"},
		// Suggestions are public: only published titles, never a draft's or rejected one's.
		"query": map[string]any{
			"bool": map[string]any{
				"must": map[string]any{
					"multi_match": map[string]any{
						"query": prefix,
						"type":  "bool_prefix",
						"fields": []string{
							"title", "title._2gram", "title._3gram",
							"title.folded", "title.folded._2gram", "title.folded._3gram",
						},
					},
				},
				"filter": []any{statusClause(statusPublished)},
			},
		},
	}
	var parsed osSearchResponse
	if err := o.doSearch(ctx, body, &parsed); err != nil {
		return nil, err
	}
	seen := make(map[string]struct{}, len(parsed.Hits.Hits))
	out := make([]string, 0, len(parsed.Hits.Hits))
	for _, h := range parsed.Hits.Hits {
		if _, dup := seen[h.Source.Title]; dup || h.Source.Title == "" {
			continue
		}
		seen[h.Source.Title] = struct{}{}
		out = append(out, h.Source.Title)
	}
	return out, nil
}

func (o *OpenSearchIndex) doSearch(ctx context.Context, body map[string]any, out any) error {
	raw, err := json.Marshal(body)
	if err != nil {
		return err
	}
	res, err := opensearchapi.SearchRequest{
		Index: []string{o.name},
		Body:  bytes.NewReader(raw),
	}.Do(ctx, o.client)
	if err != nil {
		return fmt.Errorf("search: %w", err)
	}
	defer res.Body.Close()
	if res.IsError() {
		return fmt.Errorf("search: %s", res.String())
	}
	data, err := io.ReadAll(res.Body)
	if err != nil {
		return err
	}
	return json.Unmarshal(data, out)
}

func (o *OpenSearchIndex) ListingStocks(ctx context.Context, ids []string) (map[string]int32, error) {
	out := map[string]int32{}
	if len(ids) == 0 {
		return out, nil
	}
	seen := make(map[string]struct{}, len(ids))
	uniq := make([]string, 0, len(ids))
	for _, id := range ids {
		if _, dup := seen[id]; !dup {
			seen[id] = struct{}{}
			uniq = append(uniq, id)
		}
	}
	raw, err := json.Marshal(map[string]any{"ids": uniq})
	if err != nil {
		return nil, err
	}
	res, err := opensearchapi.MgetRequest{
		Index:          o.name,
		Body:           bytes.NewReader(raw),
		SourceIncludes: []string{"stock", "status"},
	}.Do(ctx, o.client)
	if err != nil {
		return nil, fmt.Errorf("mget: %w", err)
	}
	defer res.Body.Close()
	if res.IsError() {
		return nil, fmt.Errorf("mget: %s", res.String())
	}
	var parsed struct {
		Docs []struct {
			ID     string `json:"_id"`
			Found  bool   `json:"found"`
			Source struct {
				Stock  *int32 `json:"stock"`
				Status string `json:"status"`
			} `json:"_source"`
		} `json:"docs"`
	}
	if err := json.NewDecoder(res.Body).Decode(&parsed); err != nil {
		return nil, fmt.Errorf("mget: %w", err)
	}
	for _, d := range parsed.Docs {
		if d.Found && d.Source.Status != statusDeleted && d.Source.Stock != nil {
			out[d.ID] = *d.Source.Stock
		}
	}
	return out, nil
}
