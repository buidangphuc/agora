## MODIFIED Requirements

### Requirement: Independent Scalability & Fusion Windowing

The system SHALL decouple query-time fusion resources from deep pagination offsets. Each leg of a hybrid search SHALL read
`HYBRID_FUSION_WINDOW` candidates for every page inside the window, so that the fused order does not depend on the page.

#### Scenario: Search within fusion window executes multi-strategy fusion
- **WHEN** `from + size <= HYBRID_FUSION_WINDOW`
- **THEN** multi-strategy candidate retrieval and RRF fusion are executed

#### Scenario: Hybrid pages inside the fusion window never repeat or skip a listing
- **WHEN** a client reads a hybrid search page by page while `from + size <= HYBRID_FUSION_WINDOW` and the index does not change
- **THEN** the joined pages hold every listing at most once, in the order of the fused score, and no listing with a better score is missing
- **VERIFIED BY**: `contexts/catalog/search/internal/retrieval/paging_property_test.go` `TestProperty_HybridPagesInsideTheFusionWindowShowEveryListingOnceBestFirst`, `contexts/catalog/search/internal/retrieval/paging_property_test.go` `TestHybridPagesStayDisjointWhenBothLegsRankAListingBelowTheFirstFifty`

#### Scenario: Deep pagination beyond fusion window falls back to BM25
- **WHEN** `from > HYBRID_FUSION_WINDOW`
- **THEN** pagination is served directly by lexical offset query
- **VERIFIED BY**: `contexts/catalog/search/internal/retrieval/engine_test.go` `TestEngine_DeepPaginationFallsBackToBM25`
