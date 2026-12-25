## MODIFIED Requirements

### Requirement: Search page follows the Search List anatomy with URL state

`/search` SHALL render: a header with `Breadcrumb`, `h1` and the result count; a filter column with
`SavedSearches` and `FilterSidebar`; and a results column with `SortBar`, active-filter `Tag`s,
`ListingGrid` (`data-testid="search-results"`) and `Pagination`. All state SHALL live in the URL:
`q, category, seller, minRating, minPrice, maxPrice, sort, page`. Changing any filter or sort SHALL reset `page`.
Facet counts SHALL be shown beside each bucket. The page SHALL work for sort and filter links without
client JavaScript.

#### Scenario: Filters are shareable URLs

- **WHEN** a buyer selects the price bucket from 100000 to 500000 and sort "price_asc"
- **THEN** the URL contains `minPrice=100000&maxPrice=499999&sort=price_asc`, and opening that URL in a new
  tab shows the same results and the same selected state
- **VERIFIED BY**: `apps/buyer/src/features/search/FilterSidebar.test.tsx` `renders buckets as links with counts and keeps q and sort`, `apps/buyer/src/features/search/FilterSidebar.test.tsx` `marks the active bucket and links back to the unfiltered URL`

#### Scenario: Changing a filter resets the page

- **WHEN** a buyer on `/search?q=ao&page=3` selects a rating filter
- **THEN** the new URL has no `page` (or `page=1`) and shows the first page of the filtered results
- **VERIFIED BY**: `apps/buyer/src/features/search/domain/url.test.ts` `resets the page when a filter or sort changes`

#### Scenario: Active filters can be removed one by one

- **WHEN** `/search?q=ao&category=c1&minRating=4` is rendered
- **THEN** three closable `Tag`s are shown, and activating the category tag navigates to
  `/search?q=ao&minRating=4`
- **VERIFIED BY**: `apps/buyer/src/features/search/ActiveFilters.test.tsx` `removing the price chip drops minPrice and maxPrice and keeps the query`

#### Scenario: Clear all filters

- **WHEN** at least one filter is active and the buyer activates "Xóa tất cả bộ lọc"
- **THEN** the URL becomes `/search` (keeping `q` only if present) and all tags disappear
- **VERIFIED BY**: `apps/buyer/src/features/search/domain/url.test.ts` `clears every filter but keeps the keyword`, `apps/buyer/src/features/search/ActiveFilters.test.tsx` `removing another chip keeps minRating, and clear-all drops it`

#### Scenario: Sort options match what the server honours

- **WHEN** the `SortBar` is rendered
- **THEN** it offers Liên quan, Mới nhất, Bán chạy, Giá thấp đến cao and Giá cao đến thấp, selecting "Bán chạy" navigates to a URL
  with `sort=best_selling`, and the active link has `aria-current="page"`
- **VERIFIED BY**: `apps/buyer/src/features/search/SortBar.test.tsx` `Sort options match what the server honours: Bán chạy is offered`, `apps/buyer/src/features/search/SortBar.test.tsx` `the active Bán chạy is marked`

#### Scenario: Best-selling sort orders results by sold count

- **GIVEN** listings with `sold_count` 7, 3 and 0 match the keyword
- **WHEN** a buyer selects "Bán chạy"
- **THEN** the results appear in the order 7, 3, 0 and opening `/search?q=<keyword>&sort=best_selling` in a new tab shows the same order
- **VERIFIED BY**: `apps/buyer/src/features/search/SortBar.test.tsx` `Sort options match what the server honours: Bán chạy link keeps the query, resets the page and keeps minRating`, `apps/buyer/src/features/search/data.test.ts` `Best-selling sort: sort=best_selling maps to SORT_BY_BEST_SELLING`, `contexts/catalog/search/internal/index/projection_integration_test.go` `TestIT_BR9_BestSellingOrdersBySoldCountMissingCountsAsZero`

#### Scenario: An unknown sort value falls back to relevance

- **WHEN** a buyer opens `/search?q=<keyword>&sort=top_rated`
- **THEN** the page renders the relevance order with "Liên quan" marked `aria-current="page"` and no error
- **VERIFIED BY**: `apps/buyer/src/features/search/domain/url.test.ts` `An unknown sort value falls back to relevance`, `apps/buyer/src/features/search/SortBar.test.tsx` `An unknown sort value falls back to relevance`
