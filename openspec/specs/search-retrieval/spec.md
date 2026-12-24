# search-retrieval Specification

## Purpose
Defines `search`'s hybrid retrieval: lexical and semantic candidates fused with Reciprocal Rank Fusion, filters that constrain every leg, a semantic similarity floor, fail-open behaviour when a strategy or the model server is down, optional re-ranking, index-time embedding, and rebuilding the read model by replaying listing events.

## Requirements

### Requirement: Multi-strategy candidate retrieval

The system SHALL support concurrent candidate retrieval across multiple independent strategies: Lexical (BM25), Semantic (Dense Vector k-NN), and Behavioral.

#### Scenario: Lexical strategy returns matching keyword candidates
- **WHEN** a search query is executed under lexical strategy
- **THEN** matching candidates with positive BM25 scores are returned

#### Scenario: Semantic strategy returns dense vector nearest neighbors
- **WHEN** a search query is vectorized and executed under semantic strategy
- **THEN** top nearest neighbor candidates based on cosine similarity are returned

#### Scenario: Multi-strategy retrieval executes strategies concurrently
- **WHEN** a hybrid query executes against the retrieval engine
- **THEN** both lexical and semantic retrieval stages run concurrently within configured deadlines
- **VERIFIED BY**: contexts/catalog/search/internal/retrieval/spec_hybrid_test.go › TestEngine_StrategiesRunConcurrently (two legs of 250 ms finish in under 500 ms). Not verifiable end to end: overlap in time is not observable through the gateway (see design.md, E2E verification).

### Requirement: In-process Reciprocal Rank Fusion

The system SHALL combine ranked candidate lists using in-process Reciprocal Rank Fusion ($RRF(d) = \sum \frac{w_s}{k + r_s(d)}$) with rank deduplication.

#### Scenario: Items present in multiple candidate lists are boosted
- **WHEN** an item appears in both lexical and semantic candidate lists
- **THEN** its fused RRF score is strictly greater than if it appeared in only one list
- **VERIFIED BY**: contexts/catalog/search/internal/retrieval/fusion_test.go › TestRRF_BoostsItemsAppearingInMultipleLists. Not verifiable end to end: the fused score is not on the wire, only an order that depends on the whole index (see design.md, E2E verification).

#### Scenario: RRF constant k stabilizes rank position weights
- **WHEN** candidates are merged using RRF with parameter $k=60$
- **THEN** rank scores decrease smoothly without outlier score dominance
- **VERIFIED BY**: contexts/catalog/search/internal/retrieval/spec_hybrid_test.go › TestRRF_ConstantKFlattensRankScores. Not verifiable end to end: `HYBRID_RRF_K` is deployment configuration and the scores are not on the wire (see design.md, E2E verification).

#### Scenario: Strategy weights scale individual strategy influence
- **WHEN** strategy weights are adjusted
- **THEN** the higher-weighted strategy exerts proportional influence on the final candidate ordering
- **VERIFIED BY**: contexts/catalog/search/internal/retrieval/fusion_test.go › TestRRF_WeightsScaleStrategyInfluence. Not verifiable end to end: the weights are deployment configuration (`HYBRID_LEXICAL_WEIGHT`, `HYBRID_SEMANTIC_WEIGHT`), not a request field (see design.md, E2E verification).

### Requirement: Strategy Fail-Open Resiliency

The system SHALL fail open cleanly when an individual retrieval strategy encounters errors or timeouts.

#### Scenario: Semantic strategy timeout degrades to lexical results
- **WHEN** the semantic embedding or vector query exceeds its deadline
- **THEN** the engine completes the search using lexical candidates without failing the request
- **VERIFIED BY**: `contexts/catalog/search/internal/retrieval/engine_test.go` `TestEngine_SlowEmbeddingDegradesToLexical`

#### Scenario: Model server unavailability fails open
- **WHEN** the embedding model server is unreachable
- **THEN** the search request succeeds by falling back to lexical search
- **VERIFIED BY**: `contexts/catalog/search/internal/retrieval/engine_test.go` `TestEngine_FailOpenWhenEmbeddingFails`; `contexts/catalog/search/internal/retrieval/engine_test.go` `TestEngine_SlowEmbeddingDegradesToLexical`; `contexts/catalog/search/internal/retrieval/embed_client_down_test.go` `TestHTTPEmbedClient_ServerDownIsAnError`

#### Scenario: Degraded search responses maintain facet aggregations
- **WHEN** hybrid search degrades to lexical
- **THEN** facet counts (category, price range, rating, seller) are accurately returned
- **VERIFIED BY**: `contexts/catalog/search/internal/retrieval/hybrid_filters_test.go` `TestEngine_DegradedResponseKeepsLexicalFacets`

### Requirement: Structured filters constrain every retrieval leg

The system SHALL apply every structured filter of a request (status, `in_stock`, category, seller, price range, `tag.<group>`, `sku.<group>`) to every retrieval leg, the semantic k-NN leg included, inside the vector query's own filter so the nearest neighbours are found among the matching listings rather than post-filtered. In HYBRID mode the total and the facet aggregations SHALL describe the same filtered, fused candidate set the hits come from; a leg's own k is never reported as the total.

#### Scenario: In-stock filter excludes a sold-out listing from semantic candidates
- **WHEN** a buyer searches in HYBRID mode with `in_stock=true` for a word that only the semantic leg matches, and a sold-out listing is semantically identical to an in-stock one
- **THEN** the in-stock listing is among the hits and the sold-out listing is not
- **VERIFIED BY**: `contexts/catalog/search/internal/index/hybrid_filters_integration_test.go` `TestIT_Knn_FiltersConstrainNeighboursAndScoreScale`

#### Scenario: Price range filter constrains semantic candidates
- **WHEN** a buyer searches in HYBRID mode with a price range for a word that only the semantic leg matches, and one listing is inside the range and one outside
- **THEN** only the listing inside the range is among the hits
- **VERIFIED BY**: `contexts/catalog/search/internal/index/opensearch_test.go` `TestFilters_SameClausesInBothLegs`, `contexts/catalog/search/internal/index/hybrid_filters_integration_test.go` `TestIT_Knn_FiltersConstrainNeighboursAndScoreScale`

#### Scenario: Hybrid facets and total describe the fused candidate set
- **WHEN** a buyer searches in HYBRID mode and the semantic leg contributes a listing the lexical leg does not match
- **THEN** the category facet counts sum to the response total and count that semantic-only listing
- **VERIFIED BY**: `contexts/catalog/search/internal/retrieval/hybrid_filters_test.go` `TestEngine_TotalAndFacetsFollowFusedSet`, `contexts/catalog/search/internal/index/hybrid_filters_integration_test.go` `TestIT_FacetsForIDs`

### Requirement: Semantic similarity floor

The system SHALL drop a semantic candidate whose cosine similarity to the query is below `HYBRID_SEMANTIC_MIN_SCORE` (default 0.65, calibrated for bge-small-en-v1.5 by `contexts/catalog/search/scripts/semantic_floor_probe.py`; a value of -1 or less disables it), in HYBRID and SEMANTIC mode, because k-NN has no natural cutoff and would otherwise return the k nearest listings for any text. A query whose lexical leg is empty and whose semantic candidates are all below the floor SHALL return zero hits and a zero total. OpenSearch reports `(1 + cosine) / 2` for a `cosinesimil` k-NN query; the floor is configured as a cosine and converted.

#### Scenario: Unrelated text returns no semantic candidates
- **WHEN** a buyer searches in HYBRID mode for a term that matches no listing lexically and is semantically unrelated to every listing
- **THEN** the answer is 200 with no hits and a total of zero
- **VERIFIED BY**: `contexts/catalog/search/internal/retrieval/hybrid_floor_test.go` `TestEngine_SemanticFloorDropsUnrelatedCandidates`, `contexts/catalog/search/internal/config/config_test.go` `TestSemanticMinScoreDefault`

#### Scenario: A related listing survives the similarity floor
- **WHEN** a buyer searches in HYBRID mode for a term that matches no listing lexically but is a semantic alias of a listing's title
- **THEN** that listing is among the hits and an unrelated listing is not
- **VERIFIED BY**: `contexts/catalog/search/internal/retrieval/hybrid_floor_test.go` `TestEngine_SemanticFloorKeepsRelatedAndPartiallyDrops`

#### Scenario: The default floor is calibrated
- **WHEN** `search` starts without `HYBRID_SEMANTIC_MIN_SCORE`
- **THEN** the floor is a cosine of 0.65
- **VERIFIED BY**: contexts/catalog/search/internal/config/config_test.go › TestSemanticMinScoreDefault. Not verifiable end to end: the e2e overlay sets its own floor for the fake TEI, so a black-box run cannot observe the default.

#### Scenario: Unrelated neighbours do not inflate total or paging
- **WHEN** a buyer searches in HYBRID mode for a keyword shared by three listings in an index holding many unrelated listings
- **THEN** the total is three and there is no next page
- **VERIFIED BY**: `contexts/catalog/search/internal/retrieval/hybrid_floor_test.go` `TestEngine_SemanticFloorDropsUnrelatedCandidates`, `contexts/catalog/search/internal/retrieval/hybrid_filters_test.go` `TestEngine_TotalAndFacetsFollowFusedSet`

### Requirement: Additive SearchMode Contract

The system SHALL support explicit search mode selection (`HYBRID`, `LEXICAL`, `SEMANTIC`) via the `search_mode` field in `SearchListingsRequest`.

#### Scenario: Unspecified search mode defaults to hybrid
- **WHEN** `search_mode` is `SEARCH_MODE_UNSPECIFIED`
- **THEN** the engine defaults to hybrid retrieval
- **VERIFIED BY**: `contexts/catalog/search/internal/retrieval/attribution_test.go` `TestSearchAttributionEngineReportsEffectiveMode`

#### Scenario: Explicit lexical mode skips vector embedding
- **WHEN** `search_mode` is `SEARCH_MODE_LEXICAL`
- **THEN** only lexical search is executed and no embedding call is made
- **VERIFIED BY**: `contexts/catalog/search/internal/retrieval/engine_test.go` `TestEngine_ExplicitLexicalMode`

#### Scenario: Explicit semantic mode queries vector index
- **WHEN** `search_mode` is `SEARCH_MODE_SEMANTIC`
- **THEN** dense vector retrieval is performed
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/attribution_test.go` `TestSearchAttributionSemanticRequestReportsSemanticWithItsHits`

### Requirement: Optional Cross-Encoder Re-ranking Stage

The system SHALL support an optional re-ranking stage on top fused candidates when enabled by configuration.

#### Scenario: Reranker scores top candidates
- **WHEN** `ENABLE_RERANKER` is enabled
- **THEN** top-$M$ fused candidates are re-scored via the cross-encoder endpoint

#### Scenario: Reranker failure falls back to RRF order
- **WHEN** the reranker endpoint fails or times out
- **THEN** results are returned in their original RRF fused order
- **VERIFIED BY**: `contexts/catalog/search/internal/retrieval/engine_test.go` `TestEngine_RerankFailureKeepsRRFOrder`

### Requirement: Index-time Vector Embedding with Fail-Open

The system SHALL vectorize listings upon ingestion and fail open without blocking catalog writes or sending to DLQ.

#### Scenario: Published listing receives embedding at index time
- **WHEN** a `ListingChanged` event is ingested
- **THEN** its text is vectorized and indexed into the OpenSearch `embedding` field
- **VERIFIED BY**: `contexts/catalog/search/internal/events/listing_test.go` `TestListingEventHandler_VectorizesPublishedListing`; `contexts/catalog/search/internal/retrieval/embed_client_test.go` `TestHTTPEmbedClient_EmbedSuccess`

#### Scenario: Embedding failure marks vector_pending without DLQ
- **WHEN** model server vectorization fails during indexing
- **THEN** the listing document is indexed with `vector_pending = true` and no error is raised to DLQ
- **VERIFIED BY**: `contexts/catalog/search/internal/events/listing_test.go` `TestListingEventHandler_EmbeddingFailureMarksVectorPending`

#### Scenario: Fine-grained price or status update preserves existing embedding
- **WHEN** a `ListingPricingChanged` event occurs
- **THEN** the document price is partially updated without overwriting or clearing the existing embedding
- **VERIFIED BY**: `contexts/catalog/search/internal/events/listing_test.go` `TestListingEventHandler_PricingChangePreservesEmbedding`, `contexts/catalog/search/internal/index/opensearch_test.go` `TestPartialUpdate_NoUpsertUsesVersionGuardScript`

### Requirement: Rebuild Read-Model by Kafka Event Replay

The system SHALL support full index rebuilds including vector embeddings by replaying Kafka `listing.events` onto a new index.

#### Scenario: Replaying listing events generates dense embeddings
- **WHEN** `listing.events` topic is replayed from offset zero
- **THEN** the target index is fully populated with both text and vector fields
- **VERIFIED BY**: `contexts/catalog/search/internal/app/indexer_replay_integration_test.go` `TestNewGroupRebuildsAnIndexWithEmbeddings`

#### Scenario: Version guard prevents stale events during re-indexing
- **WHEN** an out-of-order event arrives during replay
- **THEN** the external version guard rejects the stale version
- **VERIFIED BY**: `contexts/catalog/search/internal/index/tombstone_integration_test.go` `TestIT_Upsert_PlainStaleUpsertOnLiveDocIsNoop`

### Requirement: Independent Scalability & Fusion Windowing

The system SHALL decouple query-time fusion resources from deep pagination offsets. Each leg of a hybrid search SHALL read
`HYBRID_FUSION_WINDOW` candidates for every page inside the window, so that the fused order does not depend on the page.
The total of a hybrid search SHALL count only listings that a page can show: at most `HYBRID_FUSION_WINDOW` fused candidates
when the lexical matches fit in the window, and the lexical total when they do not.

#### Scenario: Search within fusion window executes multi-strategy fusion
- **WHEN** `from + size <= HYBRID_FUSION_WINDOW`
- **THEN** multi-strategy candidate retrieval and RRF fusion are executed

#### Scenario: Hybrid pages inside the fusion window never repeat or skip a listing
- **WHEN** a client reads a hybrid search page by page while `from + size <= HYBRID_FUSION_WINDOW` and the index does not change
- **THEN** the joined pages hold every listing at most once, in the order of the fused score, and no listing with a better score is missing
- **VERIFIED BY**: `contexts/catalog/search/internal/retrieval/paging_property_test.go` `TestProperty_HybridPagesInsideTheFusionWindowShowEveryListingOnceBestFirst`, `contexts/catalog/search/internal/retrieval/paging_property_test.go` `TestHybridPagesStayDisjointWhenBothLegsRankAListingBelowTheFirstFifty`

#### Scenario: A hybrid total promises only pages that hold listings
- **GIVEN** a query with 150 lexical matches and 200 other semantic candidates above the floor, and a query with 250 lexical matches
- **WHEN** a buyer opens every page that the total of the first page promises
- **THEN** every page reports the same total, 200 for the first query and 250 for the second, and no page is empty
- **AND** the facets of the first query count the same 200 listings
- **VERIFIED BY**: `contexts/catalog/search/internal/retrieval/paging_property_test.go` `TestHybridTotalPromisesOnlyPagesThatHoldListings`

#### Scenario: Deep pagination beyond fusion window falls back to BM25
- **WHEN** `from > HYBRID_FUSION_WINDOW`
- **THEN** pagination is served directly by lexical offset query
- **VERIFIED BY**: `contexts/catalog/search/internal/retrieval/engine_test.go` `TestEngine_DeepPaginationFallsBackToBM25`

### Requirement: Pending vectors are healed by a periodic sweep

The search indexer SHALL, every `VECTOR_SWEEP_INTERVAL` (a positive Go duration, default 1 minute), embed the title and
description of every live document with `vector_pending = true`, as the event path does, in pages of at most 100, and
SHALL write only `embedding` and `vector_pending = false`. The write SHALL apply only when the document has not changed
since it was read. A sweep SHALL stop after 5 failures in a row, and the next one SHALL continue after the last document
it tried. A failure SHALL NOT stop the indexer or write to a dead-letter topic, and a sweep SHALL log at most one line,
without listing text or user ids.

#### Scenario: A listing indexed during a model server outage becomes searchable by meaning
- **GIVEN** a published listing was indexed with `vector_pending = true` because the model server failed
- **WHEN** the model server answers again and the next sweep runs
- **THEN** its document holds the vector of its title and description with `vector_pending = false`, a semantic search finds it, and its version, `created_at`, stock and text are unchanged
- **VERIFIED BY**: `contexts/catalog/search/internal/index/vector_sweep_integration_test.go` `TestIT_VectorSweep_ListingIndexedDuringAnOutageBecomesSearchable`

#### Scenario: An event that lands between the read and the write of a sweep wins
- **GIVEN** a sweep has read a pending listing
- **WHEN** an event changes its title before the sweep writes the vector
- **THEN** the sweep writes nothing, the listing stays pending with the new title, and the next sweep stores the vector of the new text
- **VERIFIED BY**: `contexts/catalog/search/internal/index/vector_sweep_integration_test.go` `TestIT_VectorSweep_EventBetweenReadAndWriteWins`

#### Scenario: A sweep never touches a deleted listing
- **GIVEN** a sweep has read a pending listing
- **WHEN** the listing is deleted, or its document is removed, before the sweep writes the vector
- **THEN** the tombstone keeps its version and gets no vector, and no removed document is created again
- **VERIFIED BY**: `contexts/catalog/search/internal/index/vector_sweep_integration_test.go` `TestIT_VectorSweep_TombstoneStaysATombstone`

#### Scenario: A sweep during an outage writes nothing and logs one line
- **GIVEN** 50 listings are pending and the model server is down
- **WHEN** three sweeps run
- **THEN** each stops after 5 failures in a row, writes no document and logs one line without listing text, and one sweep after the recovery heals all 50
- **VERIFIED BY**: `contexts/catalog/search/internal/vectorsweep/sweep_test.go` `TestSweep_ModelServerDownStopsEarlyWithOneLine`

#### Scenario: Listings that always fail do not block the others
- **GIVEN** more pending listings than one batch, of which more than 5 in a row always fail
- **WHEN** the sweep runs three times
- **THEN** every other listing is healed
- **VERIFIED BY**: `contexts/catalog/search/internal/vectorsweep/sweep_test.go` `TestSweep_FailingDocumentsDoNotBlockTheOthers`, `contexts/catalog/search/internal/vectorsweep/sweep_test.go` `TestSweep_HealsMoreThanOneBatch`

#### Scenario: A sweep ends when the index still shows healed listings as pending
- **GIVEN** the index keeps returning listings that the sweep has already written
- **WHEN** one sweep runs
- **THEN** it embeds each listing once and returns
- **VERIFIED BY**: `contexts/catalog/search/internal/vectorsweep/sweep_test.go` `TestSweep_StaleReadsDoNotLoop`

#### Scenario: Two indexer replicas sweep the same listings
- **GIVEN** 125 pending listings
- **WHEN** two sweeps run at the same time
- **THEN** every listing holds the vector of its own text, its version is unchanged and none is pending
- **VERIFIED BY**: `contexts/catalog/search/internal/index/vector_sweep_integration_test.go` `TestIT_VectorSweep_PagesThroughMoreThanOneBatchWithTwoReplicas`

#### Scenario: The indexer sweeps on its interval
- **GIVEN** `VECTOR_SWEEP_INTERVAL` is unset, valid, or one of `soon`, `0s` and `-1m`
- **WHEN** the indexer starts
- **THEN** it sweeps every interval, 1 minute by default, and refuses an invalid value with an error that names the key
- **VERIFIED BY**: `contexts/catalog/search/internal/app/indexer_test.go` `TestRunIndexerSweepsPendingVectorsOnItsInterval`, `contexts/catalog/search/internal/config/config_test.go` `TestVectorSweepIntervalDefaultsAndRefusesInvalid`
