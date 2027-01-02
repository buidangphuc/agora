## ADDED Requirements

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
