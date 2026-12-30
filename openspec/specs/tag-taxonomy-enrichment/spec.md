# tag-taxonomy-enrichment Specification

## Purpose
Defines how listings are enriched with classified tags: ai's internal tag classification and taxonomy mining and promotion, the SPU tags and per-variant SKU attributes the search read model stores, the filters and dynamic facets search offers on them, and the search page that shows them.

## Requirements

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

### Requirement: Offline Candidate Exploration and Mining

The system SHALL provide an offline exploration pipeline (`POST /api/v1/ai/tags/explore`) that processes batches of raw listings and SKU variants to mine emergent technical specifications and register them into a candidate exploration pool.

#### Scenario: Candidate Tag Discovery from Raw Batch

- **GIVEN** a batch of unclassified listings containing recurring technical specs (e.g. "Công suất 100W", "Dung lượng 20000mAh", "Vải Linen Tự Nhiên")
- **WHEN** offline exploration is executed with support threshold $N \ge 2$ and confidence $\ge 0.80$
- **THEN** the system discovers candidate clusters, calculates occurrence frequencies, and registers candidate tags with status `EXPLORING`.

### Requirement: Promotion Gating to Canonical Search Facet

The system SHALL provide a promotion gating engine (`POST /api/v1/ai/tags/promote`) that elevates validated candidate tags to canonical filter facets, immediately updating online classification and search facet aggregations.

#### Scenario: Candidate Tag Promoted to Canonical Filter Facet

- **GIVEN** an exploring candidate tag (e.g. `cong-suat-100w`) that satisfies catalog frequency and confidence criteria
- **WHEN** promotion is executed with target category and bound synonyms
- **THEN** the tag status transitions to `PROMOTED` (`is_canonical = true`), and every listing classified or re-indexed after the promotion carries the tag, so search facets include it for those listings.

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

### Requirement: Search Responses Carry Dynamic Facets

`SearchListingsResponse.facets` (and `RunSavedSearchResponse.facets`) SHALL include `tags` and `skus`: one entry per facet group present in the matched set, each with value buckets (`key` = tag slug, `count` = number of matching LISTINGS). `skus` counts only listings reachable through an in-stock variant that also satisfies every active `sku.*` filter, so a bucket's count is the result size after adding that value.

#### Scenario: Search Response Carries Dynamic Facets

- **GIVEN** published listings with classified SPU tags and variants
- **WHEN** a buyer searches for their keyword through the gateway
- **THEN** `facets.tags` lists a `connectivity` group with the `bluetooth-5-3` bucket and `facets.skus` lists `color` and `capacity` groups, each bucket counting listings.
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/search_test.go` `TestSearchHandler`

### Requirement: Search Page Offers Dynamic Facets

The `/search` page SHALL render one filter group per `facets.skus` and `facets.tags` group (a variant group hides a same-named SPU group), as links that toggle the tag slug in the URL parameter `sku.<group>` or `tag.<group>` (comma-separated), show the count beside each bucket, list each selected value as a removable active-filter chip, and keep every other URL parameter. The state is the URL; nothing is client-side.

#### Scenario: Selecting a Dynamic Facet Narrows Results and Reflects in the URL

- **GIVEN** published listings with different variant colors indexed for a keyword
- **WHEN** a buyer opens `/search` for that keyword and selects the `xanh-navy` bucket of the color facet
- **THEN** the URL contains `sku.color=xanh-navy`, only listings with an in-stock navy variant remain, and the selected value is shown as an active filter chip.
- **VERIFIED BY**: `apps/buyer/src/features/search/FilterSidebar.test.tsx` `toggles a value in the URL: a second value is added, a selected one removed`, `apps/buyer/src/features/search/data.test.ts` `sku.color and tag.* from the URL reach the gateway request`, `apps/buyer/src/lib/gateway/search.test.ts` `sends tag.* / sku.* selections as comma-joined request filters`, `apps/buyer/src/lib/gateway/search.test.ts` `maps facets.tags and facets.skus (bigint counts) and an empty response`, `apps/buyer/src/features/search/ActiveFilters.test.tsx` `shows one removable chip per selected tag value and a clear-all link`, `contexts/catalog/search/internal/events/listing_test.go` `TestListingEventHandler_IndexesClassifiedTagsAndSkus`, `contexts/catalog/search/internal/index/attributes_integration_test.go` `TestIT_Attr_SkuFiltersDoNotMatchAcrossVariants`, `contexts/catalog/search/internal/index/attributes_integration_test.go` `TestIT_Attr_FacetsCountListingsAndOnlyInStockVariants`

### Requirement: Tag Classification Is Internal

`AIService.ClassifyTags` SHALL be callable only by a service principal holding the scope `ai.classify`; it SHALL NOT be routed by the gateway, and no user role SHALL be granted the scope.

#### Scenario: Tag Classification Is Not Reachable At The Edge

- **WHEN** an anonymous caller and a signed-in buyer call `/platform.ai.v1.AIService/ClassifyTags` through the gateway
- **THEN** both calls fail with `unimplemented` (HTTP 501) and no classification is returned.
- **VERIFIED BY**: `edge/gateway/internal/edge/unrouted_test.go` `TestInternalRPCsAreNotRoutedAtTheEdge`

### Requirement: Tag routes require an authenticated principal

Every tag route of ai (`POST /api/v1/ai/tags/classify`, `/classify-sku-hierarchy`, `/explore`, `/promote` and `GET /api/v1/ai/tags`) SHALL require a bearer token that ai verifies itself against its `AUTH_API_KEYS`: comma-separated `subject:scope|scope:sha256hex` entries, where the digest is the sha256 of the raw token, so no raw token is configured. The read routes (`classify`, `classify-sku-hierarchy`, list) SHALL accept a principal holding scope `ai.classify` or `admin`; the mutating routes (`explore`, `promote`) SHALL accept only a principal holding scope `admin`. A request without a valid token SHALL be refused with 401 and a valid token that lacks the scope with 403, and a refused request SHALL NOT change the taxonomy. A user's JWT SHALL NOT be accepted (only the gateway verifies JWTs).

#### Scenario: Anonymous tag requests are refused

- **WHEN** a caller without an `Authorization` header calls each of the five tag routes, the mutating ones with a valid body
- **THEN** every call answers 401 and the taxonomy is unchanged
- **VERIFIED BY**: `contexts/ai/ai/tests/integration/test_tag_routes.py` `test_missing_token_is_401`

#### Scenario: A buyer's token is refused

- **WHEN** a signed-in buyer presents the session JWT the gateway accepts (or any other wrong bearer token) to a read route and to `promote`
- **THEN** both answer 401 and the taxonomy is unchanged
- **VERIFIED BY**: `contexts/ai/ai/tests/integration/test_tag_routes.py` `test_session_jwt_is_refused_and_leaves_the_taxonomy_unchanged`

#### Scenario: A read-only service principal cannot mutate the taxonomy

- **WHEN** a service principal holding only `ai.classify` classifies and lists tags, then calls `explore` and `promote`
- **THEN** classify and list answer 200, `explore` and `promote` answer 403, and no candidate is registered or promoted
- **VERIFIED BY**: `contexts/ai/ai/tests/integration/test_tag_routes.py` `test_service_key_gets_only_the_read_routes`

#### Scenario: An admin principal explores and promotes

- **WHEN** an admin principal explores a batch and promotes the discovered candidate
- **THEN** both answer 200 and the tag is promoted and canonical
- **VERIFIED BY**: `contexts/ai/ai/tests/integration/test_tag_routes.py` `test_explore_then_promote_then_list`; `contexts/ai/ai/tests/integration/test_tag_routes.py` `test_admin_key_gets_all_routes`; `contexts/ai/ai/tests/integration/test_tag_routes.py` `test_service_key_gets_only_the_read_routes`

#### Scenario: Admin access needs an admin key, and placeholder keys are refused in production

- **WHEN** no `AUTH_API_KEYS` entry carries the `admin` scope, or outside dev/local/test `AUTH_API_KEYS` is empty or has an entry hashing a known placeholder token
- **THEN** no principal holds `admin` on the REST routes, and startup refuses the empty or placeholder configuration
- **VERIFIED BY**: contexts/ai/ai/tests/integration/test_tag_routes.py (`test_service_key_gets_only_the_read_routes`, `test_admin_key_gets_all_routes`) and contexts/ai/ai/tests/unit/core/test_config.py (`test_production_rejects_api_keys_hashing_a_known_weak_token`). Not verifiable end to end: the stack runs with the local environment and configured keys (design.md).

### Requirement: Tag taxonomy survives a restart

ai SHALL always store its canonical tags and exploring candidates in Redis and load them at startup, so that a tag promoted through `POST /api/v1/ai/tags/promote` is still canonical, and an explored candidate still a candidate, after ai restarts. A promotion SHALL be durable before it is acknowledged: if the store cannot be written the call SHALL answer 503 and leave the taxonomy unchanged. The REST routes and gRPC `ClassifyTags` SHALL answer from the same registry. A store outage at startup SHALL NOT stop the service, which serves the seed taxonomy until the store can be read.

#### Scenario: Promoted and exploring tags survive a restart

- **WHEN** an admin promotes a tag, a second candidate is explored but left exploring, and ai is restarted
- **THEN** after the restart the promoted tag is canonical (listed as promoted and carried by a classification, with its bound synonym) and the other is still an exploring candidate
- **VERIFIED BY**: `contexts/ai/ai/tests/integration/test_taxonomy_restart.py` `test_promoted_tag_and_candidates_survive_restart`, `contexts/ai/ai/tests/unit/modules/tag_classifier/test_store.py` `test_restore_overlays_the_seed_and_survives_a_new_service`

#### Scenario: A failed store write fails the promotion

- **WHEN** the taxonomy store cannot be written during `promote`
- **THEN** the call answers 503 and the tag is still only a candidate
- **VERIFIED BY**: contexts/ai/ai/tests/unit/modules/tag_classifier/test_curation.py › test_promote_persists_before_applying_and_drops_the_candidate. Not verifiable end to end: failing Redis would break every service sharing the stack (design.md).

#### Scenario: A store outage at startup serves the seed taxonomy

- **WHEN** the store cannot be read at startup and later recovers
- **THEN** the service starts with the seed taxonomy, and the next `promote` or `explore` loads the stored state before applying its change
- **VERIFIED BY**: contexts/ai/ai/tests/unit/modules/tag_classifier/test_curation.py (`test_explore_persistence_is_best_effort`) and contexts/ai/ai/tests/unit/modules/tag_classifier/test_store.py. Not verifiable end to end: same reason (design.md).

#### Scenario: REST and gRPC share one registry

- **WHEN** a tag is promoted through the REST route
- **THEN** gRPC `ClassifyTags` returns it for a matching title, and a restart restores it for both
- **VERIFIED BY**: contexts/ai/ai/tests/integration/test_taxonomy_restart.py › test_promoted_tag_and_candidates_survive_restart. Not verifiable end to end: the gateway does not route `ClassifyTags` (internal, service principal only).

#### Scenario: Persistence is always on, in its own database

- **WHEN** ai starts with the default settings
- **THEN** the taxonomy is stored in Redis database `TAXONOMY_REDIS_DATABASE` (default 5), and setting it to the same database as `REDIS_DATABASE` fails startup
- **VERIFIED BY**: contexts/ai/ai/tests/unit/core/test_taxonomy_settings.py. Not verifiable end to end: the stack always runs with persistence on.

### Requirement: Curation keeps one official tag per name

`promote` SHALL refuse the whole request with 422 `unknown_tag` when a slug is neither a candidate nor an official tag, and with 409
`duplicate_tag` when a candidate has the name or a synonym of an official tag. The error SHALL name the slugs. `explore` SHALL
NOT register a candidate that has the name or a synonym of an official tag. A classification of a request without a category
SHALL name no category.

#### Scenario: An unknown slug is refused

- **WHEN** an admin promotes an explored candidate and the misspelled slug `bluetoth-5-3`
- **THEN** the call answers 422 `unknown_tag` with that slug, and neither the taxonomy nor the store changes
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/tag_classifier/test_curation.py` `test_promote_refuses_a_slug_that_nobody_knows`, `contexts/ai/ai/tests/integration/test_tag_routes.py` `test_promote_refuses_an_unknown_slug`

#### Scenario: An official tag is not offered again

- **WHEN** an admin explores two listings with "128GB", which the official tag `128gb` names
- **THEN** no candidate `bo-nho-128gb` is registered or stored
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/tag_classifier/test_curation.py` `test_explore_does_not_offer_an_official_tag_again`

#### Scenario: A candidate with the name of an official tag is refused

- **WHEN** an official tag gets the name of a candidate as a synonym, and an admin then promotes the candidate
- **THEN** the call answers 409 `duplicate_tag` with its slug
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/tag_classifier/test_curation.py` `test_promote_refuses_a_candidate_that_became_the_name_of_an_official_tag`

#### Scenario: A classification without a category names none

- **WHEN** a caller classifies a title without a category id
- **THEN** `category_id` of the response is empty
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/tag_classifier/test_golden.py` `test_replay_matches_ai`

### Requirement: Pending tags are healed by a periodic sweep

The search indexer SHALL periodically classify every live document with `tags_pending = true` from its stored title,
description, category and variants, in pages of at most 100, and SHALL write only the tags, their names, the attributes of
the stored variants and `tags_pending = false`. Attributes that come from the variant options SHALL stay as they are; every
other attribute SHALL come from the new classification. The write SHALL apply only when the document has not changed since
it was read. A sweep SHALL stop after 5 failures in a row, and the next one SHALL continue after the last document it tried.
A failure SHALL NOT stop the indexer or write to a dead-letter topic, and a sweep SHALL log at most one line, without
listing text or user ids.

#### Scenario: A listing indexed during an AI outage gets its tags without a new event
- **GIVEN** a published listing with two variants was indexed with `tags_pending = true` because the tag classifier failed
- **WHEN** the classifier answers again and the next sweep runs
- **THEN** a tag filter and a classified variant filter find it, `tags_pending` is false, its colours and sizes are kept, and its version, `created_at`, stock, text and variant prices are unchanged
- **VERIFIED BY**: `contexts/catalog/search/internal/index/tag_sweep_integration_test.go` `TestIT_TagSweep_ListingIndexedDuringAnOutageGetsItsTags`

#### Scenario: A listing event that lands between the read and the write of a tag sweep wins
- **GIVEN** a tag sweep has read a listing with pending tags
- **WHEN** an event changes its title before the sweep writes the tags
- **THEN** the sweep writes nothing, the listing stays pending with the new title, and the next sweep stores the tags of the new text
- **VERIFIED BY**: `contexts/catalog/search/internal/index/tag_sweep_integration_test.go` `TestIT_TagSweep_EventBetweenReadAndWriteWins`

#### Scenario: A stock change survives a tag sweep
- **GIVEN** a listing with pending tags
- **WHEN** a variant sells out between the read and the write of a tag sweep, and an older stock event arrives after the next one
- **THEN** the variant gets its tags and stays sold out
- **VERIFIED BY**: `contexts/catalog/search/internal/index/tag_sweep_integration_test.go` `TestIT_TagSweep_StockChangeWins`

#### Scenario: A tag sweep never touches a deleted listing
- **GIVEN** a tag sweep has read a listing with pending tags
- **WHEN** the listing is deleted, or its document is removed, before the sweep writes the tags
- **THEN** the tombstone keeps its version and gets no tags, and no removed document is created again
- **VERIFIED BY**: `contexts/catalog/search/internal/index/tag_sweep_integration_test.go` `TestIT_TagSweep_TombstoneStaysATombstone`

#### Scenario: A tag sweep during an outage writes nothing and logs one line
- **GIVEN** 50 listings have pending tags and the classifier is down
- **WHEN** three tag sweeps run
- **THEN** each stops after 5 failures in a row, writes no document and logs one line without listing text, and one sweep after the recovery heals all 50
- **VERIFIED BY**: `contexts/catalog/search/internal/tagsweep/sweep_test.go` `TestSweep_ClassifierDownStopsEarlyWithOneLine`

#### Scenario: Listings that cannot be classified do not block the others
- **GIVEN** more listings with pending tags than one batch, of which more than 5 in a row always fail
- **WHEN** the tag sweep runs three times
- **THEN** every other listing is healed
- **VERIFIED BY**: `contexts/catalog/search/internal/tagsweep/sweep_test.go` `TestSweep_FailingDocumentsDoNotBlockTheOthers`

#### Scenario: A tag sweep ends when the index still shows healed listings as pending
- **GIVEN** the index keeps returning listings that the tag sweep has already written
- **WHEN** one tag sweep runs
- **THEN** it classifies each listing once and returns
- **VERIFIED BY**: `contexts/catalog/search/internal/tagsweep/sweep_test.go` `TestSweep_StaleReadsDoNotLoop`
