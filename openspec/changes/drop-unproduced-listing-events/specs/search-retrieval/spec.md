## REMOVED Requirements

### Requirement: Index-time Vector Embedding with Fail-Open

**Reason**: Its price event is gone.

**Migration**: See "Listings are embedded at index time and fail open".

## ADDED Requirements

### Requirement: Listings are embedded at index time and fail open

The system SHALL vectorize listings upon ingestion and fail open without blocking catalog writes or sending to DLQ.

#### Scenario: Published listing receives embedding at index time
- **WHEN** a `ListingChanged` event is ingested
- **THEN** its text is vectorized and indexed into the OpenSearch `embedding` field
- **VERIFIED BY**: `contexts/catalog/search/internal/events/listing_test.go` `TestListingEventHandler_VectorizesPublishedListing`; `contexts/catalog/search/internal/retrieval/embed_client_test.go` `TestHTTPEmbedClient_EmbedSuccess`

#### Scenario: Embedding failure marks vector_pending without DLQ
- **WHEN** model server vectorization fails during indexing
- **THEN** the listing document is indexed with `vector_pending = true` and no error is raised to DLQ
- **VERIFIED BY**: `contexts/catalog/search/internal/events/listing_test.go` `TestListingEventHandler_EmbeddingFailureMarksVectorPending`
