package index

import (
	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
)

func ratingClause(floor int32) map[string]any {
	return map[string]any{"range": map[string]any{"rating_avg": map[string]any{"gte": floor}}}
}

// Listing status filter key and the only status served when the caller names none.
const (
	filterStatus    = "status"
	filterInStock   = "in_stock"
	StatusPublished = "published"
	StatusDraft     = "draft"
)

func statusClause(v string) map[string]any {
	return map[string]any{"term": map[string]any{filterStatus: v}}
}

// buildFilterClauses is the single place structured filters become OpenSearch
// filter clauses, shared by every retrieval strategy so hits, totals and facets
// see the same set.
//
// Visibility default: unless the filter set already carries a "status", a term
// status=published clause is added, so a draft, rejected or unspecified document
// is never matched by a caller that forgot the filter. A given status is used as
// is; whether the caller may ask for a non-published status is the handler's
// decision (handler.effectiveFilters), not the index's.
func buildFilterClauses(filters map[string]string, categoryID string, minPrice, maxPrice int64, minRating int32) []any {
	clauses := make([]any, 0, len(filters)+4)
	if _, has := filters[filterStatus]; !has {
		clauses = append(clauses, statusClause(StatusPublished))
	}
	// tag.<group> / sku.<group> become facet clauses (attributes.go), never raw terms.
	attrClauses, _, attrKeys := attrFilterClauses(filters)
	clauses = append(clauses, attrClauses...)
	for k, v := range filters {
		if attrKeys[k] {
			continue
		}
		if k == filterInStock {
			// D4: in_stock is not a document field; "true" keeps only listings with
			// projected stock > 0 (a doc without stock does not match a range). The
			// handler rejects any other value; it never becomes a raw term.
			if v == "true" {
				clauses = append(clauses, map[string]any{"range": map[string]any{"stock": map[string]any{"gt": 0}}})
			}
			continue
		}
		clauses = append(clauses, map[string]any{"term": map[string]any{k: v}})
	}
	if categoryID != "" {
		clauses = append(clauses, map[string]any{"term": map[string]any{"category_id": categoryID}})
	}
	if minPrice > 0 || maxPrice > 0 {
		rangeQ := map[string]any{}
		if minPrice > 0 {
			rangeQ["gte"] = minPrice
		}
		if maxPrice > 0 {
			rangeQ["lte"] = maxPrice
		}
		clauses = append(clauses, map[string]any{"range": map[string]any{"price": rangeQ}})
	}
	if minRating > 0 {
		clauses = append(clauses, ratingClause(minRating))
	}
	return clauses
}

// sortClause is the key sort shared by both retrieval legs; nil means relevance.
// SORT_BY_NEWEST orders by creation time (D7), most recent first, listings with
// no recorded creation time last, ties by the id keyword (never _id).
func sortClause(sortBy searchv1.SortBy) []any {
	switch sortBy {
	case searchv1.SortBy_SORT_BY_PRICE_ASC:
		return []any{
			map[string]any{"price": map[string]any{"order": "asc"}},
			map[string]any{"id": map[string]any{"order": "asc"}},
		}
	case searchv1.SortBy_SORT_BY_PRICE_DESC:
		return []any{
			map[string]any{"price": map[string]any{"order": "desc"}},
			map[string]any{"id": map[string]any{"order": "asc"}},
		}
	case searchv1.SortBy_SORT_BY_NEWEST:
		return []any{
			map[string]any{"created_at": map[string]any{"order": "desc", "missing": "_last", "unmapped_type": "date"}},
			map[string]any{"id": map[string]any{"order": "asc"}},
		}
	case searchv1.SortBy_SORT_BY_BEST_SELLING:
		return []any{
			map[string]any{"sold_count": map[string]any{"order": "desc", "missing": 0, "unmapped_type": "long"}},
			map[string]any{"created_at": map[string]any{"order": "desc", "missing": "_last", "unmapped_type": "date"}},
			map[string]any{"id": map[string]any{"order": "asc"}},
		}
	}
	return nil
}
