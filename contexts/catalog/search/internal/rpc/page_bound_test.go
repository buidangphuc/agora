package rpc_test

import (
	"strconv"
	"testing"

	"google.golang.org/grpc/codes"
	"google.golang.org/grpc/status"

	searchv1 "github.com/buidangphuc/agora/packages/go/gen/platform/search/v1"
	"github.com/buidangphuc/agora/contexts/catalog/search/internal/retrieval"
)

func boundedSearchReq(cursor string, size int32) *searchv1.SearchListingsRequest {
	return &searchv1.SearchListingsRequest{Query: "iPhone", Page: pageReq(cursor, size)}
}

// Scenario: A page inside the window is served.
func TestSearchPageAtWindowEdgeIsServed(t *testing.T) {
	mi := &mockIndex{}
	h := newHandler(t, mi, newFakeSaved())
	if _, err := h.SearchListings(userCtx("buyer_1", "search:read"), boundedSearchReq("9950", 50)); err != nil {
		t.Fatalf("cursor 9950 size 50: %v", err)
	}
	if mi.searchCalls != 1 {
		t.Errorf("search calls = %d, want 1", mi.searchCalls)
	}
}

// Scenario: A page beyond the window is invalid.
func TestSearchPageBeyondWindowInvalidArgument(t *testing.T) {
	for _, cursor := range []string{"9951", "1000000"} {
		t.Run(cursor, func(t *testing.T) {
			mi := &mockIndex{}
			h := newHandler(t, mi, newFakeSaved())
			_, err := h.SearchListings(userCtx("buyer_1", "search:read"), boundedSearchReq(cursor, 50))
			if status.Code(err) != codes.InvalidArgument {
				t.Fatalf("code = %v (%v), want InvalidArgument", status.Code(err), err)
			}
			if status.Convert(err).Message() != "page out of range" {
				t.Errorf("message = %q, want %q", status.Convert(err).Message(), "page out of range")
			}
			if mi.searchCalls != 0 {
				t.Errorf("OpenSearch was called %d times for an out-of-window page", mi.searchCalls)
			}
		})
	}
}

// Scenario: A saved-search listing is bounded the same way.
func TestListSavedSearchesBeyondWindowInvalidArgument(t *testing.T) {
	repo := newFakeSaved()
	h := newHandler(t, &mockIndex{}, repo)
	ctx := userCtx("buyer_1", "search:read")
	_, err := h.ListSavedSearches(ctx, &searchv1.ListSavedSearchesRequest{Page: pageReq("20000", 10)})
	if status.Code(err) != codes.InvalidArgument {
		t.Fatalf("code = %v (%v), want InvalidArgument", status.Code(err), err)
	}
	if _, err := h.ListSavedSearches(ctx, &searchv1.ListSavedSearchesRequest{Page: pageReq("9990", 10)}); err != nil {
		t.Fatalf("cursor 9990 size 10: %v", err)
	}
}

// Scenario: A malformed cursor still means offset zero.
func TestSearchMalformedCursorIsOffsetZero(t *testing.T) {
	for _, cursor := range []string{"abc", "-5"} {
		t.Run(cursor, func(t *testing.T) {
			mi := &mockIndex{}
			h := newHandler(t, mi, newFakeSaved())
			res, err := h.SearchListings(userCtx("buyer_1", "search:read"), boundedSearchReq(cursor, 10))
			if err != nil {
				t.Fatalf("cursor %q: %v", cursor, err)
			}
			if len(res.GetHits()) != 2 || mi.searchCalls != 1 {
				t.Errorf("hits = %d, search calls = %d", len(res.GetHits()), mi.searchCalls)
			}
		})
	}
}

// Scenario: Deep paging inside the window in hybrid mode reports lexical.
func TestHybridDeepPagingStillReportsLexical(t *testing.T) {
	eng := attrEngine(&retrieval.MockEmbedClient{Dim: 4}, nil, false)
	h := attrHandler(t, eng)
	res := attrSearch(t, h, &searchv1.SearchListingsRequest{
		Query: "laptop", SearchMode: searchv1.SearchMode_SEARCH_MODE_HYBRID, Page: pageReq(strconv.Itoa(200), 10),
	})
	if res.GetModelVersion() != "lexical@v1" {
		t.Errorf("model_version = %q, want lexical@v1", res.GetModelVersion())
	}
}
