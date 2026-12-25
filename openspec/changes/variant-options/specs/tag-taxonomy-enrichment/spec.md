## MODIFIED Requirements

### Requirement: Online SPU and Granular SKU Tag Classification

The system SHALL provide high-performance online inference endpoints (`POST /api/v1/ai/tags/classify` and `POST /api/v1/ai/tags/classify-sku-hierarchy`) that normalize text, resolve synonyms, and extract canonical filter facets for both parent listings and child SKU variants. The taxonomy SHALL have no facet group for colour or size: those come from the options of a variant (capability `variant-options`).

#### Scenario: SPU Level Tag Classification

- **GIVEN** a seller provides a product title and description (e.g., "Tai nghe Bluetooth 5.3 chống ồn ANC sạc nhanh 65W GaN")
- **WHEN** the seller requests tag classification via `/api/v1/ai/tags/classify`
- **THEN** the system returns matching canonical tags (`bluetooth-5-3`, `chong-on-chu-dong-anc`, `sac-nhanh-65w-gan`) mapped to their respective facet groups (`connectivity`, `feature`, `power`) in under 10ms.
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/tag_classifier/test_golden.py` `test_replay_matches_ai`

#### Scenario: Granular SKU Level Hierarchical Classification

- **GIVEN** a parent listing with multiple child SKU variants (e.g. "Titan Tự Nhiên / 256GB" and "Xanh Navy / 512GB")
- **WHEN** hierarchical classification is invoked via `/api/v1/ai/tags/classify-sku-hierarchy`
- **THEN** each SKU inherits common parent SPU tags while resolving its specific variant dimensions (`capacity`, `ram`, `power`, `material`, `edition`), and outputs an OpenSearch 2.11 nested document structure.
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/tag_classifier/test_golden.py` `test_replay_matches_ai`

#### Scenario: A colour or size tag cannot be promoted

- **WHEN** an admin calls `POST /api/v1/ai/tags/promote` with the target facet group `color` or `size`
- **THEN** the call answers 422 and the taxonomy is unchanged
- **VERIFIED BY**: `contexts/ai/ai/tests/integration/test_tag_routes.py` `test_a_colour_or_size_tag_cannot_be_promoted`

### Requirement: Search Read-Model Carries Classified SPU Tags and Nested SKU Attributes

The search indexer SHALL classify every created or updated listing through ai's tag classifier (gRPC `AIService.ClassifyTags`, called as a service principal) and store, on the listing's OpenSearch document, its canonical SPU tags as `group:slug` keywords (`facet_tags`) and one object per variant in a `nested` field (`skus`) with that variant's own attributes (`attrs`: colour and size from its options, the other groups from the classifier), price, stock and `is_in_stock`. A listing whose variant carries `is_in_stock = true` only when that variant's stock is above zero. A classifier failure SHALL NOT fail or delay indexing: the document is written with `tags_pending`, with the variants, colours and sizes of the event, and keeps the tags it already had in the other groups.

#### Scenario: Listing Events Index SPU Tags

- **GIVEN** a seller publishes a listing titled "Tai nghe Bluetooth 5.3 chống ồn ANC sạc nhanh 65W GaN"
- **WHEN** the listing event has been indexed
- **THEN** `SearchListings` with the filter `tag.connectivity` = `bluetooth-5-3` returns the listing, and the same search with `tag.connectivity` = `wifi-6` does not.
- **VERIFIED BY**: `contexts/catalog/search/internal/taxonomy/classifier_test.go` `TestClassify_SendsServicePrincipalAndMapsVariants`; `contexts/catalog/search/internal/events/listing_test.go` `TestListingEventHandler_IndexesClassifiedTagsAndSkus`; `contexts/catalog/search/internal/index/attributes_integration_test.go` `TestIT_Attr_TagFilterAndCombinedWithSku`; `contexts/ai/ai/tests/unit/transport/test_ai_servicer.py` `test_classify_tags_without_variants_returns_spu_tags`

#### Scenario: Classifier Outage Does Not Block Indexing

- **GIVEN** ai's tag classifier is unreachable or answers an error
- **WHEN** a listing event is indexed
- **THEN** the listing is searchable by its title, its document carries `tags_pending`, and the tags it had before in the groups of the classifier stay stored.
- **VERIFIED BY**: Go test `contexts/catalog/search/internal/events/listing_test.go` › `TestListingEventHandler_ClassifierOutageDoesNotFailIngestion` and `contexts/catalog/search/internal/index/attributes_integration_test.go` › `TestIT_Attr_TagsPendingKeepsStoredTags`. Not verifiable end to end: it needs ai stopped, which no scenario may do to the shared stack.

### Requirement: SKU Filters Match One In-Stock Variant

A request filter `sku.<group>` (comma-separated slugs: OR inside a group, AND across groups) SHALL match a listing only when a SINGLE variant that is in stock carries every requested attribute. Filters `tag.<group>` SHALL match the listing's SPU tags. A value of `sku.color` or `sku.size` that is not in the list of variant options, a malformed group (not `[a-z][a-z0-9_]{0,31}`) or slug (not `[a-z0-9][a-z0-9-]{0,63}`) SHALL be rejected with `invalid_argument` by `SearchListings`, `SaveSearch` and `RunSavedSearch`.

#### Scenario: SKU Filters Match One Variant, Not Across Variants

- **GIVEN** a published listing with variants "Titan Tự Nhiên / 256GB" and "Xanh Navy / 512GB" in stock, and a second listing with variants "Xanh Navy / 256GB" and "Titan Tự Nhiên / 512GB"
- **WHEN** a buyer searches with `sku.color` = `xanh-navy` and `sku.capacity` = `512gb`
- **THEN** only the first listing is returned (the second has both values, but on different variants).
- **VERIFIED BY**: `contexts/catalog/search/internal/index/attributes_integration_test.go` `TestIT_Attr_SkuFiltersDoNotMatchAcrossVariants`

#### Scenario: Sold-Out Variants Do Not Satisfy SKU Filters

- **GIVEN** a published listing whose only "Xanh Navy / 512GB" variant has stock 0, and another with that variant in stock
- **WHEN** a buyer searches with `sku.color` = `xanh-navy` and `sku.capacity` = `512gb`
- **THEN** only the listing whose matching variant is in stock is returned.
- **VERIFIED BY**: `contexts/catalog/search/internal/index/attributes_integration_test.go` `TestIT_Attr_VariantStockEventUpdatesNestedInStock`, `contexts/catalog/search/internal/index/attributes_integration_test.go` `TestIT_Attr_SkuFiltersDoNotMatchAcrossVariants`

#### Scenario: Malformed Facet Filters Are Rejected

- **WHEN** a buyer calls `SearchListings` with the filter `sku.Colour Name` = `x` or `tag.color` = `den:other`
- **THEN** the call fails with `invalid_argument` and no search is run.
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/visibility_test.go` `TestEffectiveFilters`, `contexts/catalog/search/internal/rpc/visibility_handler_test.go` `TestSearchListings_VisibilityPolicy`

#### Scenario: Unknown Colour Or Size Is Refused

- **WHEN** a buyer calls `SearchListings` with the filter `sku.color` = `do,mau-la` or `sku.size` = `size-l`
- **THEN** the call fails with `invalid_argument` and no search is run
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/visibility_test.go` `TestEffectiveFilters`
