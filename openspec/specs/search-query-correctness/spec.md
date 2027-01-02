# search-query-correctness Specification

## Purpose
Defines what "newest" means in search ordering and how search treats rating while no rating is indexed, so that the
sort and filter controls a buyer sees do what they say.

## Requirements

### Requirement: Newest-first orders by creation time in every search mode

`search` SHALL record each listing's creation time from the `occurred_at` of its `ListingChanged` CREATED event,
SHALL keep it unchanged across later updates, and SHALL record it even when the CREATED event arrives after a newer
update. `SORT_BY_NEWEST` SHALL order hits by creation time, most recent first, with ties broken by listing id, and
listings without a recorded creation time last. An explicit `SORT_BY_NEWEST`, `SORT_BY_PRICE_ASC` or
`SORT_BY_PRICE_DESC` SHALL determine the order of the returned hits in every search mode, including
`SEARCH_MODE_HYBRID` and the default mode with a non-empty query.
Both price sorts SHALL order listings of one price by listing id, ascending.

#### Scenario: Newest-first lists the most recently created listing first

- **GIVEN** a seller creates and publishes listing A, then listing B, then updates listing A's description, all with a shared unique keyword in the title
- **WHEN** a buyer searches for that keyword with `SORT_BY_NEWEST` through the gateway
- **THEN** within 30 seconds the hits are B then A
- **VERIFIED BY**: `contexts/catalog/search/internal/index/created_at_integration_test.go` `TestIT_SortNewest_OrdersByCreationTimeMissingLast`, `contexts/catalog/search/internal/events/listing_test.go` `TestListingEventHandler_CreatedAtOnlyFromCreated`

#### Scenario: Newest-first holds in hybrid search

- **GIVEN** the listings A and B of the previous scenario
- **WHEN** a buyer searches for that keyword with `SORT_BY_NEWEST` and `SEARCH_MODE_HYBRID`, then with `SORT_BY_NEWEST` and no search mode
- **THEN** both responses return B then A
- **VERIFIED BY**: `contexts/catalog/search/internal/retrieval/keysort_test.go` `TestEngine_KeySortBypassesFusion`, `contexts/catalog/search/internal/index/created_at_integration_test.go` `TestIT_SortNewest_OrdersByCreationTimeMissingLast`

#### Scenario: A late create event still records the creation time

- **GIVEN** a seller has created and published a real listing whose title carries a unique keyword, and a listing id that the read-model does not hold
- **WHEN** a `ListingChanged` UPDATED for that id (status published, a title with the same keyword) with `occurred_at` T2 is published to `listing.events`, followed by its `ListingChanged` CREATED with `occurred_at` T1, where the real listing's creation is before T1 and T1 is before T2
- **THEN** within 30 seconds a `SORT_BY_NEWEST` search for that keyword returns the out-of-order listing first, with the UPDATED event's title, and the real listing second
- **VERIFIED BY**: `contexts/catalog/search/internal/index/created_at_integration_test.go` `TestIT_CreatedAt_LateCreatedAfterNewerUpdatedStillRecords`, `contexts/catalog/search/internal/events/listing_test.go` `TestListingEventHandler_CreatedAtOnlyFromCreated`

#### Scenario: Pages of a price sort hold listings of one price once
- **GIVEN** 60 published listings of one price
- **WHEN** a buyer reads a search sorted by price, ascending or descending, in pages of 10, and shown listings are updated without a new price between the pages
- **THEN** the joined pages hold each of the 60 listings once, ordered by listing id
- **VERIFIED BY**: `contexts/catalog/search/internal/index/sort_price_integration_test.go` `TestIT_SortPrice_PagesShowEveryListingOfOnePriceOnceWhileListingsAreUpdated`, `contexts/catalog/search/internal/index/opensearch_test.go` `TestSortPrice_BothLegsOrderByPrice`

### Requirement: Free-text search and suggestions match without accents

The lexical search and `Suggest` SHALL match the title, and the lexical search also the description, both as written and
with Vietnamese accents and the letter `đ` folded to ASCII, whether the query carries accents or not. A title that holds
the query as written SHALL rank before an otherwise equal title that matches only after folding. On an index created
before the folded fields, search and suggestions SHALL keep matching the text as written and SHALL NOT fail.

#### Scenario: A buyer who types without accents finds an accented listing
- **GIVEN** a published listing whose title has Vietnamese accents
- **WHEN** a buyer types that title without accents in the search bar and submits it
- **THEN** the search bar suggests the title and the search page shows the listing
- **VERIFIED BY**: `contexts/catalog/search/internal/index/accents_integration_test.go` `TestIT_Search_MatchesWithoutAccents`, `contexts/catalog/search/internal/index/accents_integration_test.go` `TestIT_Suggest_MatchesWithoutAccents`

#### Scenario: The letter đ is folded
- **GIVEN** a published listing titled 'Áo đỏ'
- **WHEN** a buyer searches for 'do'
- **THEN** the listing is among the hits
- **VERIFIED BY**: `contexts/catalog/search/internal/index/accents_integration_test.go` `TestIT_Search_MatchesWithoutAccents`

#### Scenario: The exact word ranks before a word of another tone
- **GIVEN** published listings titled 'Bàn gỗ' and 'Bán gỗ'
- **WHEN** a buyer searches for 'bàn', and then for 'bán'
- **THEN** the first search returns 'Bàn gỗ' first and the second returns 'Bán gỗ' first
- **VERIFIED BY**: `contexts/catalog/search/internal/index/accents_integration_test.go` `TestIT_Search_ExactAccentsRankFirst`

#### Scenario: An index without the folded fields still answers
- **GIVEN** an index created before this change that holds a listing titled 'Điện thoại'
- **WHEN** a buyer searches for 'điện thoại' and asks for suggestions for 'điện th'
- **THEN** both return the listing and neither call fails
- **VERIFIED BY**: `contexts/catalog/search/internal/index/accents_integration_test.go` `TestIT_Search_IndexWithoutFoldedFieldsKeepsWorking`

### Requirement: Brand and origin filter a search

Search SHALL index the brand and the origin of a listing, filter by `brand_code` and `origin_country`, and count listings by brand.

#### Scenario: Search filters and counts by brand

- **WHEN** listings of several brands and origins are searched with `brand_code` and `origin_country`
- **THEN** only the matching listings are found and the brand facet counts the listings of each brand
- **VERIFIED BY**: `contexts/catalog/search/internal/index/facets_integration_test.go` `TestIT_BrandAndOriginFilterAndBrandCounts`

#### Scenario: A listing without a brand is not counted

- **WHEN** the matching listings include one with no brand
- **THEN** it is not counted in any brand and a brand filter does not find it
- **VERIFIED BY**: `contexts/catalog/search/internal/index/facets_integration_test.go` `TestIT_BrandAndOriginFilterAndBrandCounts`

### Requirement: A saved search is limited and unique

A saved search SHALL keep its filters, hold at most 200 characters of trimmed words, and exist once per user, words (case ignored) and filters.

#### Scenario: Saved words are trimmed and limited

- **WHEN** a user saves words with spaces around them, or more than 200 characters
- **THEN** the words are stored trimmed, and too long words are refused with `SAVED_SEARCH_TOO_LONG`
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/saved_search_test.go` `TestSaveSearchTrimsAndLimitsTheWords`

#### Scenario: The same search is saved once

- **WHEN** a user saves the same words, in another case, with the same filters again
- **THEN** the stored row is returned and no row is added
- **VERIFIED BY**: `contexts/catalog/search/internal/store/savedsearch_test.go` `TestTheSameSearchIsSavedOnce`

#### Scenario: Another user does not get the stored search

- **WHEN** a second user saves the same words and filters as the owner
- **THEN** the second user does not receive the row of the owner but a new one
- **VERIFIED BY**: `contexts/catalog/search/internal/store/savedsearch_test.go` `TestTheSameSearchIsSavedOnce`
