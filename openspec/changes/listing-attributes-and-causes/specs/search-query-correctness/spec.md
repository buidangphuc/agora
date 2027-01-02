## ADDED Requirements

### Requirement: Search filters and counts by brand

Search SHALL index brand and origin, filter by brand code and count the hits of each brand.

#### Scenario: A brand filter keeps only that brand

- **WHEN** a buyer searches with a brand filter
- **THEN** every hit has that brand
- **VERIFIED BY**: `contexts/catalog/search/internal/index/attributes_integration_test.go` `TestBrandFilterAndFacet`

### Requirement: A saved search is kept once

A saved search SHALL keep its filters, hold at most 200 characters of words and exist once per user, words and filters.

#### Scenario: Saving twice keeps one row

- **WHEN** a buyer saves the same words and filters twice
- **THEN** one saved search is listed
- **VERIFIED BY**: `contexts/catalog/search/internal/rpc/saved_search_test.go` `TestSaveSearchTwiceKeepsOne`
