## ADDED Requirements

### Requirement: A saved search runs the search of the search page

`RunSavedSearch` SHALL return the hits, total and facets that `SearchListings` returns for the stored query, filters,
price range and rating floor, with no search mode, no sort and the first page. The owner check, the validation of the
stored filters and the visibility rules SHALL apply before the search runs.

#### Scenario: A saved search returns the listings of the search page
- **GIVEN** a saved search with a query, a filter, a price range and `min_rating`, and hybrid enabled
- **WHEN** the owner calls `RunSavedSearch`, and `SearchListings` with the same values
- **THEN** both return the same listing ids in the same order, the same total and the same `model_version`
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/attribution_test.go` `TestRunSavedSearchReturnsTheListingsOfTheSearchPage`

#### Scenario: A failed search of a saved search returns an error
- **WHEN** the index is unavailable and the owner calls `RunSavedSearch`
- **THEN** the call returns the error status and no response body
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/attribution_test.go` `TestRunSavedSearchFailedSearchReturnsNoResponse`

#### Scenario: Another user cannot run the saved search
- **WHEN** a user calls `RunSavedSearch` for a saved search owned by another user
- **THEN** the call fails with `NOT_FOUND` and no search runs
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/attribution_test.go` `TestSearchAttributionSavedSearchOfAnotherUserReturnsNoRequestID`

## MODIFIED Requirements

### Requirement: model_version names the retrieval path that ran

`search` SHALL set `model_version` on `SearchListingsResponse` and `RunSavedSearchResponse` to `<mode>[+rerank]@<SEARCH_RANKER_VERSION>`, where `<mode>` is `lexical`, `semantic` or `hybrid` and names the path that produced the returned hits, `+rerank` is present only when `<mode>` is `hybrid` and the cross-encoder reordered the hits (a page served by lexical, semantic or a fallback never carries `+rerank`), and `SEARCH_RANKER_VERSION` is read from the environment with default `v1`. `engine.Execute` SHALL report this mode to the handler instead of only a fallback flag.

#### Scenario: A hybrid search reports hybrid
- **WHEN** a client searches with `search_mode` hybrid, a non-empty query, sort relevance and page 1, and both legs succeed
- **THEN** `model_version` equals `hybrid@v1`
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/attribution_test.go` `TestSearchAttributionModelVersionPerPath`

#### Scenario: The reranker is reported
- **WHEN** `ENABLE_RERANKER` is true and the reranker reorders the fused hits of a hybrid search
- **THEN** `model_version` equals `hybrid+rerank@v1`
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/attribution_test.go` `TestSearchAttributionModelVersionPerPath`

#### Scenario: A reranker failure is not reported as rerank
- **WHEN** the reranker call fails and the fused order is kept
- **THEN** `model_version` equals `hybrid@v1`
- **VERIFIED BY**: `contexts/catalog/search/internal/retrieval/attribution_test.go` `TestSearchAttributionEngineReportsEffectiveMode`

#### Scenario: A fallback page never carries rerank
- **WHEN** `ENABLE_RERANKER` is true and a hybrid search is served by the lexical leg because the semantic leg failed
- **THEN** `model_version` equals `lexical@v1` and does not contain `+rerank`
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/attribution_test.go` `TestSearchAttributionModelVersionPerPath`

#### Scenario: A lexical request reports lexical
- **WHEN** a client searches with `search_mode` lexical
- **THEN** `model_version` equals `lexical@v1`
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/attribution_test.go` `TestSearchAttributionModelVersionPerPath`

#### Scenario: Semantic fallback reports lexical
- **WHEN** the embedding call fails during a semantic search and `Execute` falls back to the lexical index
- **THEN** `model_version` equals `lexical@v1`, not `semantic@v1`
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/attribution_test.go` `TestSearchAttributionModelVersionPerPath`

#### Scenario: Hybrid with a failed semantic leg reports lexical
- **WHEN** the semantic leg of a hybrid search fails and the lexical results are returned
- **THEN** `model_version` equals `lexical@v1`
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/attribution_test.go` `TestSearchAttributionModelVersionPerPath`

#### Scenario: A key sort in hybrid mode reports lexical
- **WHEN** a client requests `search_mode` hybrid with `sort_by` price ascending
- **THEN** `model_version` equals `lexical@v1`, because the lexical leg served the page
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/attribution_test.go` `TestSearchAttributionModelVersionPerPath`

#### Scenario: Deep paging beyond the fusion window reports lexical
- **WHEN** a client requests hybrid mode with an offset of at least `HYBRID_FUSION_WINDOW`
- **THEN** `model_version` equals `lexical@v1`
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/page_bound_test.go` `TestHybridDeepPagingStillReportsLexical`

#### Scenario: An empty query reports lexical
- **WHEN** a client searches with an empty query and `search_mode` hybrid
- **THEN** `model_version` equals `lexical@v1`
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/attribution_test.go` `TestSearchAttributionModelVersionPerPath`

#### Scenario: The unspecified mode resolves to the mode that ran
- **WHEN** a client searches with `search_mode` unspecified, a non-empty query, hybrid enabled and the embedding client configured
- **THEN** `model_version` equals `hybrid@v1`
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/attribution_test.go` `TestSearchAttributionModelVersionPerPath`

#### Scenario: The ranker version comes from the environment
- **WHEN** `search` starts with `SEARCH_RANKER_VERSION=v2` and a client runs a lexical search
- **THEN** `model_version` equals `lexical@v2`
- **VERIFIED BY**: `search` `internal/config` `TestSearchRankerVersionComesFromEnvironment`

#### Scenario: An unset ranker version defaults to v1
- **WHEN** `search` starts without `SEARCH_RANKER_VERSION`
- **THEN** `model_version` ends with `@v1`
- **VERIFIED BY**: `contexts/catalog/search/internal/config/ranker_version_test.go` `TestSearchRankerVersionDefaultsToV1`

#### Scenario: A saved search run reports the mode that ran
- **WHEN** the owner calls `RunSavedSearch` for a saved query, with hybrid enabled and the embedding client configured
- **THEN** `model_version` equals `hybrid@v1`
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/attribution_test.go` `TestSearchAttributionSavedSearchRunReportsTheModeThatRan`

#### Scenario: A saved search run reports lexical
- **WHEN** the handler has no retrieval engine and the owner calls `RunSavedSearch`
- **THEN** `model_version` equals `lexical@v1`
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/attribution_test.go` `TestSearchAttributionSavedSearchRunReportsLexicalAndFreshRequestID`

#### Scenario: The engine is not configured
- **WHEN** the handler has no retrieval engine and falls back to the plain index search
- **THEN** `model_version` equals `lexical@v1`
- **VERIFIED BY**: `search` `internal/rpc` `TestSearchAttributionModelVersionPerPath`
