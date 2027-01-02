# ui-discovery Specification

## Purpose
Defines the discovery routes of `buyer` (`/`, `/search`, `/vouchers`) and the shared components they
own (`ListingCard`, `ListingGrid`, `SearchBar`, `FilterSidebar`, `SortBar`, `CategoryBar`,
`FlashSaleBlock`), following Ant Design Pro's List › Search List and List › Card List anatomies on the
`ui-core-components` set.

## Requirements

### Requirement: Home page is composed of independently streamed blocks

`/` SHALL be a server component composed, in order, of: loyalty widget (logged-in only), hero, service hubs,
category grid, flash sale (only with real campaign data), recommendations, feed, recently viewed. The feed SHALL be
titled "Sản phẩm mới", show the newest published listings and link to `/search` with "Xem thêm sản phẩm". There SHALL be
no Mall brands row. Every block that awaits data (categories, flash sale, feed, recommendations, recently
viewed) SHALL sit in its own
`Suspense` boundary with a `Skeleton` fallback of the same footprint, and `/` SHALL have a `loading.tsx`.
Client code SHALL be limited to leaf islands (countdown, favorite, tracking, assistant, loyalty).

#### Scenario: Slow block does not block the page

- **WHEN** the listings call for the feed takes several seconds while categories resolve immediately
- **THEN** the hero, hubs and category grid are visible first and the feed area shows `ListingCard` skeletons
  until its data arrives

#### Scenario: Block failure degrades locally

- **WHEN** the recommendations or recently-viewed query fails or returns no items
- **THEN** that block is not rendered (no empty heading) and every other block still renders
- **VERIFIED BY**: `apps/buyer/src/features/home/blocks.test.tsx` `RecommendationsRow hides when the recommendation call fails`

#### Scenario: Feed failure shows a recovery action

- **WHEN** the feed query fails
- **THEN** an `Alert` of type error with a retry link to `/` is shown in the feed area instead of an empty grid
- **VERIFIED BY**: `apps/buyer/src/features/home/data.test.ts` `reports a failed feed, not an empty one, when the gateway call rejects`

#### Scenario: The personal row follows the flash sale

- **WHEN** the home page renders with every block present
- **THEN** the recommendations come directly after the flash sale and before the feed, and recently viewed comes after the feed
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/(home)/page.test.tsx` `puts the personal row directly after the flash sale and before the feed`

#### Scenario: A new product is in the home feed

- **WHEN** a seller publishes a product and a guest opens `/`
- **THEN** the section "Sản phẩm mới" holds a card of that product

#### Scenario: The feed is named after what it shows

- **WHEN** the feed renders listings
- **THEN** its heading is "Sản phẩm mới" and its link "Xem thêm sản phẩm" opens `/search`
- **VERIFIED BY**: `apps/buyer/src/features/home/blocks.test.tsx` `names the feed after what it shows and links to all products`

### Requirement: Shared listing grid and card are the single product tile

`ListingGrid` and `ListingCard` SHALL render every product tile on the discovery routes. A card SHALL use
`Image` with `aspect="square"`, show title (14px, two-line clamp), `PriceTag` (brand colour) with the real price only, a Freeship `Tag`
when the listing is actually free-ship, rating (12px) only when the gateway returns a review aggregate with
count > 0, and a favorite button whose state follows what the buyer saved. A card SHALL NOT show a sold count unless the gateway returns one, and SHALL
NOT show a strike-through price, a discount badge or a MALL badge. The first 6 cards of a
page SHALL load their image eagerly; all later cards SHALL use `loading="lazy"`. `ListingGrid` SHALL render
2 columns at 375px, 3 at `sm`, 4 at `md`, 6 at `lg`, and an `Empty` when `listings` is empty. Public props of
both components SHALL remain backward compatible so other phases can keep using them.

#### Scenario: Card reserves its image box

- **WHEN** a `ListingCard` is rendered before its image has loaded
- **THEN** the image container already has a 1:1 box and the card's height does not change when the image loads
- **VERIFIED BY**: `apps/buyer/src/features/listing/ListingCard.test.tsx` `reserves a 1:1 image box`; `e2e/tests/e2e/features/frontend/discovery_ui.feature` `Card reserves its image box`

#### Scenario: Image fallback keeps the layout

- **WHEN** a listing has no image or the image fails to load
- **THEN** a placeholder is shown inside the same 1:1 box
- **VERIFIED BY**: `packages/web/ui/src/adapters/Image.test.tsx` `the box is square before and after a failed load and the fallback shows`

#### Scenario: Below-the-fold images are lazy

- **WHEN** a grid of 24 cards is rendered
- **THEN** images of cards 1-6 are not `loading="lazy"` and images of cards 7-24 have `loading="lazy"`
- **VERIFIED BY**: `apps/buyer/src/features/listing/ListingCard.test.tsx` `loads the first 6 images eagerly and the rest lazily`

#### Scenario: Empty grid offers a way out

- **WHEN** `ListingGrid` receives an empty list with an `empty` message
- **THEN** an `Empty` block shows that message and a suggestion to change keywords or filters
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBlocks.test.tsx` `shows Empty with a clear-filters action on zero results`

#### Scenario: Listing without reviews shows no rating or sold count

- **WHEN** a `ListingCard` is rendered for a listing with no review aggregate
- **THEN** no rating stars, no rating number and no sold count are rendered
- **VERIFIED BY**: `apps/buyer/src/features/listing/ListingCard.test.tsx` `renders no rating, no sold count and no fabricated promo without reviews`

#### Scenario: Card shows only the real price

- **WHEN** a `ListingCard` is rendered for a listing priced 1,250,000, including one above 5,000,000 or with a
  brand keyword in its title
- **THEN** exactly one price is shown, there is no strike-through price, no discount badge and no MALL badge
- **VERIFIED BY**: `apps/buyer/src/features/listing/ListingCard.test.tsx` `shows only the real price and never a MALL badge`

#### Scenario: Card layout works at 375px

- **WHEN** a grid is rendered in a 375px wide viewport
- **THEN** it shows 2 columns, no horizontal page scroll, and no text smaller than 12px

### Requirement: Discovery routes show only real data

Discovery routes SHALL display only data returned by the gateway. They SHALL NOT render fabricated ratings,
sold counts, strike-through prices computed from the price, discount badges, flash-sale countdowns or "% sold"
bars, Mall badges or rows derived from title or price, or hard-coded hero/hub figures. A block with no real
data SHALL be hidden; `Empty` is used only where the block is the page's purpose (search results, vouchers).
Features without a backend SHALL be hidden, not simulated. No `localStorage` voucher wallet SHALL exist: saved vouchers
come from `promotion`. The "Bán chạy" sort and the rating filter on `/search` are backed by indexed `sold_count` and `rating_avg`
and are offered.

#### Scenario: No fabricated markers on the home page

- **WHEN** `/` is rendered with listings that have no review, discount or campaign data
- **THEN** the document contains no strike-through price, no "-NN%" badge, no "ĐÃ BÁN" text, no countdown, no
  MALL badge and no star rating
- **VERIFIED BY**: `apps/buyer/src/features/home/blocks.test.tsx` `shows the grid and no fabricated markers on real data`

#### Scenario: Mall is never guessed

- **WHEN** a listing costs more than 5,000,000 or its title contains a brand keyword
- **THEN** its card shows no MALL badge
- **VERIFIED BY**: `apps/buyer/src/features/listing/ListingCard.test.tsx` `shows only the real price and never a MALL badge`

#### Scenario: Unsupported features are hidden

- **WHEN** `/search` and `/vouchers` are rendered
- **THEN** the sort options include "Bán chạy" and the voucher cards read nothing from `localStorage`
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VouchersView.test.tsx` `never touches localStorage`

### Requirement: Discovery pages use the design scale and colour rules

Discovery routes SHALL use only the type sizes 12, 14, 16, 20 and 24px, SHALL contain no arbitrary
`text-[...]` values or raw hex, and SHALL use the brand colour only on primary calls to action, prices and
badges. Service-hub tiles SHALL use neutral surfaces.

#### Scenario: Token lint passes on discovery files

- **WHEN** `fe-checks tokens` runs on `src/app/page.tsx`, `src/app/search`, `src/app/vouchers` and
  `src/features/{listing,search,home,voucher}`
- **THEN** it reports no raw hex, `rgb()` or arbitrary values
- **VERIFIED BY**: `apps/buyer/src/lib/check-tokens.test.ts` `finds no violation in the current source tree`

#### Scenario: Hub tiles are not rainbow

- **WHEN** the eight service hubs are rendered
- **THEN** every tile uses the same neutral surface and only the hub badge uses a badge colour
- **VERIFIED BY**: `apps/buyer/src/features/home/blocks.test.tsx` `renders 8 neutral hub tiles with no rainbow colours or badges`

### Requirement: Category navigation is URL-driven

`CategoryBar` SHALL render links to `/search?category=<id>` in two variants: `grid` (home) and `pills`
(horizontally scrollable, used above results). The selected category SHALL be marked with `aria-current`.
It SHALL render nothing when there are no categories.

#### Scenario: Selecting a category navigates by URL

- **WHEN** a visitor activates the "Điện thoại" category on the home grid
- **THEN** the browser navigates to `/search?category=<that id>` and the results are limited to that category

#### Scenario: Current category is announced

- **WHEN** `/search?category=c1` is rendered with `CategoryBar variant="pills"`
- **THEN** the pill for `c1` has `aria-current="true"` and the "Tất cả" pill does not
- **VERIFIED BY**: `apps/buyer/src/features/listing/CategoryBar.test.tsx` `marks the selected pill and not 'Tất cả' with aria-current`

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

### Requirement: Search results are paginated

`/search` SHALL show at most 24 results per page and a `Pagination` with `hrefFor(page)` links that preserve
every other search param. `?page=N` SHALL be resolved on the server using the existing cursor
`PageRequest` (no contract change). A `page` beyond the last page SHALL redirect to the last page; an invalid
`page` SHALL be treated as 1. On 375px `Pagination` SHALL show previous, current and next only.

#### Scenario: Page links preserve the query

- **WHEN** `/search?q=ao&sort=newest` has 60 results
- **THEN** `Pagination` shows pages 1-3 as links such as `/search?q=ao&sort=newest&page=2`, page 1 marked
  `aria-current="page"`

#### Scenario: Out-of-range page redirects

- **WHEN** a visitor opens `/search?q=ao&page=99` and only 3 pages exist
- **THEN** the response redirects to `/search?q=ao&page=3`
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBlocks.test.tsx` `redirects an out-of-range page to the last page`, `apps/buyer/src/lib/gateway/search.test.ts` `returns the last existing page when the page is out of range`

#### Scenario: Single page hides Pagination

- **WHEN** the total is 24 or fewer
- **THEN** no `Pagination` is rendered
- **VERIFIED BY**: `packages/web/ui/src/adapters/Pagination.test.tsx` `renders nothing for a single page and clamps an out-of-range current`

### Requirement: Search handles loading, empty and error states

`/search` SHALL have a `loading.tsx` showing the header, filter column skeleton and a grid of
`ListingCardSkeleton` with the same grid, so streaming a result does not shift layout. Zero results SHALL
render `Empty` with a "Xóa bộ lọc" button. A search backend failure SHALL render an `Alert` of type error
with a retry link inside the results column and SHALL NOT be shown as "no results".

#### Scenario: Loading skeleton matches the grid

- **WHEN** a filter change triggers navigation
- **THEN** the results column shows 24 `ListingCardSkeleton`s in the same grid, and the sidebar remains
- **VERIFIED BY**: Vitest `apps/buyer/src/app/(shop)/search/loading.test.tsx` › search loading › renders the header, filter column and 24 card skeletons in the real grid. Not verifiable end to end: Next serves search-param navigations from the router prefetch cache and does not show loading.tsx for them, so the skeleton is not observable in a browser (measured with the RSC request delayed).

#### Scenario: Zero results

- **WHEN** `/search?q=zzzzzz` returns no hits
- **THEN** `Empty` is shown with the text "Không tìm thấy sản phẩm" and a "Xóa bộ lọc" button linking to
  `/search`
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBlocks.test.tsx` `shows Empty with a clear-filters action on zero results`

#### Scenario: Backend failure is not a silent empty

- **WHEN** the search call throws
- **THEN** an error `Alert` with a "Thử lại" link to the same URL is shown, the header and filter column are
  still rendered, and no `Empty` is shown

### Requirement: Filters are usable on mobile

`FilterSidebar` SHALL render inline from 1024px up. Below 1024px it SHALL be hidden behind a "Bộ lọc" `Button`
(with a `Badge` showing the active filter count) that opens a `Drawer` containing the same filters with a
sticky "Áp dụng" button. Price min/max inputs SHALL validate (`FormItem` error) when min is greater than max
and SHALL NOT navigate until valid.

#### Scenario: Filters open in a drawer at 375px

- **WHEN** a visitor at 375px width opens `/search` and taps "Bộ lọc"
- **THEN** a `Drawer` opens with the category, price, rating and seller filters, focus moves into it, and
  Escape closes it and returns focus to the "Bộ lọc" button

#### Scenario: Invalid price range is rejected

- **WHEN** the buyer enters min 500000 and max 100000 and submits
- **THEN** the max field shows an error, the URL does not change, and the submit button is not left loading
- **VERIFIED BY**: `apps/buyer/src/features/search/FilterSidebar.test.tsx` `rejects min greater than max without navigating`

#### Scenario: Active count badge

- **WHEN** two filters are active at 375px
- **THEN** the "Bộ lọc" button shows a badge with `2`
- **VERIFIED BY**: `apps/buyer/src/features/search/FilterSidebar.test.tsx` `shows a count badge on the mobile trigger`

### Requirement: Mutations on discovery routes give feedback

Every mutation initiated from the discovery routes (save search, create voucher) SHALL
show a pending state (`isLoading`, width preserved), a disabled state while pending or when the action is
already done, and a success toast or a message in place. Server Actions SHALL return `{ ok, error?, data? }` and call
`revalidatePath` for the route they change.

#### Scenario: Save search shows pending then toast

- **WHEN** a buyer activates "Lưu tìm kiếm" for query "ao"
- **THEN** the button shows a spinner and is disabled until the action settles, then a success toast appears
  and the saved list contains "ao"
- **VERIFIED BY**: `apps/buyer/src/features/search/SavedSearches.test.tsx` `shows pending, then a success toast and the saved item`

#### Scenario: Save search with empty query is rejected

- **WHEN** the buyer activates "Lưu tìm kiếm" with an empty query
- **THEN** the action returns `ok: false` with an `error`, a message in place is shown, and nothing is saved
- **VERIFIED BY**: `apps/buyer/src/features/search/SavedSearches.test.tsx` `disables saving without a keyword`

#### Scenario: Server action failure shows an error toast

- **WHEN** `saveSearchAction` returns `{ ok: false, error: "..." }`
- **THEN** a message in place with that message is shown and the button is enabled again
- **VERIFIED BY**: `apps/buyer/src/features/search/SavedSearches.test.tsx` `shows an error toast with the action error and re-enables the button`, `apps/buyer/src/features/search/actions.test.ts` `returns { ok: false, error } when the gateway fails`

### Requirement: Vouchers page renders real vouchers with URL tabs

`/vouchers` SHALL render the vouchers returned by `listVouchers()` as `VoucherCard`s (code `Tag`, title,
`Progress` for real used/quota, expiry, a "Xem shop" link to `/shop/<seller id>` on a shop voucher, and a save control) under `Tabs` whose selected tab lives in `?type=`
(`all|shipping|fixed|percent`, default `all`). Tab labels SHALL show counts. An empty tab or a failed
`listVouchers()` SHALL render `Empty` with a "Xem sản phẩm" action. The seller-only `VoucherManager` SHALL
remain visible only to principals with scope `listing.write`. The page SHALL have a `loading.tsx` skeleton.

The save control SHALL be a button "Lưu", or "Đã lưu" for a voucher the buyer saved; pressing "Đã lưu" SHALL remove the
save. For a visitor "Lưu" SHALL be a link to the login page that comes back to the same tab. The control SHALL show only
on a voucher that is active, started, not ended, not used up and not bound to a user. A saved card SHALL say that saving
does not hold a use of the voucher.

#### Scenario: Tab state survives reload

- **WHEN** a visitor selects "Freeship" and reloads the page
- **THEN** the URL is `/vouchers?type=shipping` and the Freeship tab is still selected
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VouchersView.test.tsx` `builds tab URLs`, `filters cards by the selected tab and shows counts`

#### Scenario: A card links only to where its label says

- **WHEN** a card is a voucher of a shop, or a voucher of the platform
- **THEN** the shop voucher has "Xem shop" to that shop, and no card has a link that drops the code
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VouchersView.test.tsx` `a shop voucher leads to its shop, and no card has a link that drops the code`

#### Scenario: Empty tab

- **WHEN** a tab has no vouchers
- **THEN** `Empty` is shown with a "Xem sản phẩm" action linking to `/search`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/notifications/page.test.tsx` `an empty tab shows Empty inside the list area`

#### Scenario: No voucher save without a backend

- **WHEN** `/vouchers` renders vouchers
- **THEN** the save state comes from `ListMyVouchers` and nothing is read from or written to `localStorage`
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VouchersView.test.tsx` `never touches localStorage`

#### Scenario: Saved vouchers: A buyer saves and removes a voucher

- **WHEN** a signed-in buyer presses "Lưu" on a card and then "Đã lưu"
- **THEN** `SaveVoucher` and then `UnsaveVoucher` run with the voucher id, the button follows each answer, and the saved
  card says "Lưu mã không giữ lượt dùng"
- **VERIFIED BY**: `apps/buyer/src/features/voucher/SaveVoucherButton.test.tsx` `saves and removes the voucher and follows each answer`, `apps/buyer/src/features/voucher/VouchersView.test.tsx` `a saved card says that saving holds no use`

#### Scenario: Saved vouchers: A refused save keeps the button

- **WHEN** the save is refused because the voucher just stopped, or because the buyer has 100 saves
- **THEN** a Vietnamese text says why and the button still reads "Lưu"
- **VERIFIED BY**: `apps/buyer/src/features/voucher/SaveVoucherButton.test.tsx` `a refused save shows the reason and keeps the button`, `apps/buyer/src/features/voucher/actions.test.ts` `each refusal has its own text`

#### Scenario: Saved vouchers: A visitor goes to login and back

- **WHEN** a visitor presses "Lưu" on `/vouchers?type=fixed`
- **THEN** the link leads to `/login` with `returnUrl` `/vouchers?type=fixed`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/vouchers/page.test.tsx` `a visitor gets a login link that comes back to the tab`

#### Scenario: Saved vouchers: A voucher that cannot be used has no save control

- **WHEN** the list has a voucher that is stopped, ended, used up or not started
- **THEN** its card has neither "Lưu" nor "Đã lưu"
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VouchersView.test.tsx` `a voucher that cannot be used has no save control`, `apps/buyer/src/lib/gateway/promotion.test.ts` `a voucher is savable only while it can be used`

#### Scenario: Seller tools are scope gated

- **WHEN** a principal without `listing.write` opens `/vouchers`
- **THEN** `VoucherManager` is not rendered
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/vouchers/page.test.tsx` `Seller visiting the buyer voucher page sees no create form`

#### Scenario: Vouchers grid at 375px

- **WHEN** `/vouchers` is rendered at 375px
- **THEN** voucher cards are one per row and the tabs scroll horizontally without page overflow
- **VERIFIED BY**: `apps/buyer/src/features/voucher/VouchersView.test.tsx` `lays out one column at 375px and two from lg, with scrollable tabs`; `e2e/tests/e2e/features/frontend/account_ui.feature` `No horizontal scroll on mobile`

### Requirement: Search bar suggests, submits and degrades

`SearchBar` SHALL submit to `/search?q=<term>` on Enter or button, SHALL debounce suggestion requests to
`/api/suggest` by 200ms, SHALL support keyboard navigation of suggestions (ArrowUp/ArrowDown/Enter/Escape)
with `role="combobox"`/`listbox`, and SHALL show trending keywords when the input is empty and focused. A
failed suggestion request SHALL hide suggestions without a message in place. An empty submit SHALL NOT navigate.
When the gateway call fails, `/api/suggest` SHALL answer 502 and log the kind of the error without the typed query.

#### Scenario: Submit navigates to search

- **WHEN** a visitor types "ao khoac" and presses Enter
- **THEN** the browser navigates to `/search?q=ao%20khoac`
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBar.test.tsx` `submits the typed query to /search?q=`

#### Scenario: Empty submit is ignored

- **WHEN** the input is empty and the visitor presses Enter
- **THEN** no navigation happens
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBar.test.tsx` `ignores an empty submit`

#### Scenario: Suggestion failure is silent

- **WHEN** `/api/suggest` returns an error
- **THEN** the suggestion list is hidden and the input keeps working
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBar.test.tsx` `hides suggestions silently when the request fails`

#### Scenario: Keyboard selects a suggestion

- **WHEN** suggestions are open and the visitor presses ArrowDown then Enter
- **THEN** the first suggestion is submitted as the query
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBar.test.tsx` `selects the first suggestion with ArrowDown then Enter`

#### Scenario: A failed suggestion call is visible to operators

- **WHEN** the gateway call behind `/api/suggest?q=ao` fails
- **THEN** the route answers 502 with an empty list and logs the kind of the error, and the log line does not hold the query
- **VERIFIED BY**: `apps/buyer/src/app/api/suggest/route.test.ts` `answers 502 and logs the kind of the error without the query`

### Requirement: Tracking hooks are unchanged

The rework SHALL NOT change the tracking behaviour of discovery routes except that impressions are coalesced per list: every rendered `ListingGrid` SHALL announce its visible cards as one `view_item_list` per list instance (viewport threshold 0.3), with items in grid order, `index` 1..N, a shared `item_list_id` equal to the list's placement id and one shared event group id. `ListingCard` SHALL still link image and title through `TrackLink` (`select_item`); both the list impression items and the click SHALL carry `listingId`, `placementId`, `impressionId`, `modelVersion` and `position = index + 1` as `ListingGrid` passes them. `/search` SHALL announce its results through `ListingGrid` with `item_list_id = "search_results"` and `q` as the search term; `SearchImpressions` SHALL NOT be used. `RecommendationsRow` SHALL keep placement ids `home_feed` and `similar_items`. Existing `data-*` attributes and `data-testid` values SHALL be preserved.

#### Scenario: Card impression still fires once

- **WHEN** a `ListingGrid` with `placementId="home_feed"` and 3 visible cards (`impressionId` and `modelVersion` set per card) scrolls into view
- **THEN** exactly one `view_item_list` event is sent with 3 items in grid order, `index` 1, 2, 3, each carrying `itemId`, `impressionId` and `modelVersion`, all with `item_list_id="home_feed"` and one shared event group id

#### Scenario: Card click still records select_item

- **WHEN** a visitor clicks the image or the title of a card
- **THEN** a `select_item` event with the same attribution fields is sent before navigation to `/listing/<id>`, and navigation is not blocked

#### Scenario: Search results still emit a batched impression

- **WHEN** `/search?q=ao` renders 24 results
- **THEN** one `view_item_list` event with `item_list_id="search_results"`, `search_term="ao"` and 24 items indexed 1..24 in grid order is sent, and no `SearchImpressions` component is rendered
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBlocks.listId.test.tsx` `[One request per rendered list] results are announced once: a single view_item_list entry and one beacon per listing (no SearchImpressions`

#### Scenario: Attribution survives the Suspense rework

- **WHEN** the recommendations row streams in after the hero
- **THEN** its list impression carries `item_list_id="home_feed"` and its card click events carry `placementId="home_feed"`
- **VERIFIED BY**: `apps/buyer/src/features/home/listIds.test.tsx` `RecommendationsRow home_feed beacons carry the response request id (served placement %j)`; `apps/buyer/src/features/listing/ListingCard.test.tsx` `keeps the tracking payloads unchanged`

### Requirement: Search page 1 shows labelled sponsored slots

`/search` SHALL, on page 1 when the organic search succeeded with at least one item, request up to 2 sponsored slots
from `SponsoredService.ListSponsoredSlots` with placement `search` and the selected category, and render each as a
listing card labelled "Tài trợ" before the organic grid. A sponsored listing that also appears in the organic items of
that page SHALL be shown only as the sponsored slot. The page SHALL NOT request slots for page 2 or later.

#### Scenario: Sponsored slot is shown labelled in its category

- **WHEN** a guest opens `/search?category=<c>` where an ACTIVE campaign exists for a published listing L in category c
- **THEN** the page shows L in an element `sponsored-slot` that contains the text "Tài trợ", positioned before the first organic card
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBlocks.test.tsx` `Sponsored slot is shown labelled in its category`; `apps/buyer/src/features/search/SearchBlocks.test.tsx` `Sponsored slot precedes the organic results`; `apps/buyer/src/lib/gateway/promotion.test.ts` `listSponsoredSlotSet maps slots`; `contexts/growth/promotion/internal/sponsored/sponsored_serving_test.go` `TestListSlotsSearchExcludesOtherCategory`

#### Scenario: Sponsored listing is not duplicated in organic results

- **WHEN** the sponsored listing L also matches the organic search of page 1
- **THEN** L appears exactly once on the page, inside `sponsored-slot`, and zero times in `search-results`
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBlocks.test.tsx` `Sponsored listing is not duplicated in organic results`

#### Scenario: Page 2 has no sponsored slots

- **WHEN** a visitor opens `/search?page=2`
- **THEN** zero `sponsored-slot` elements are rendered and `ListSponsoredSlots` is not called
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBlocks.test.tsx` `Page 2 has no sponsored slots`

#### Scenario: Slot service failure leaves organic results intact

- **WHEN** `ListSponsoredSlots` fails with UNAVAILABLE or does not answer within 150 ms while the organic search succeeds
- **THEN** the page responds 200 with the organic grid, count and pagination unchanged and zero `sponsored-slot` elements
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBlocks.test.tsx` `Slot service failure leaves organic results intact`

#### Scenario: No slots when the organic search has no results

- **WHEN** the organic search returns zero items for the query
- **THEN** the page shows "Không tìm thấy sản phẩm" and zero `sponsored-slot` elements
- **VERIFIED BY**: `apps/buyer/src/features/search/SearchBlocks.test.tsx` `No slots when the organic search has no results`

#### Scenario: Unpublished sponsored listing is dropped

- **WHEN** a returned slot points to a listing that `GetListing` reports as missing or not published
- **THEN** that slot is not rendered and the other slots still render
- **VERIFIED BY**: `apps/buyer/src/features/ads/data.test.ts` `drops slots whose listing is missing or unpublished`

#### Scenario: At most two slots are rendered

- **WHEN** the service returns 4 slots for the request
- **THEN** exactly 2 `sponsored-slot` elements are rendered, the first 2 in response order, and the request carried limit 2
- **VERIFIED BY**: `apps/buyer/src/features/ads/data.test.ts` `requests and renders at most two slots`

### Requirement: Home feed shows labelled sponsored slots

The home feed block SHALL request up to 2 sponsored slots with placement `home` and no category, render each as a
listing card labelled "Tài trợ" before the feed items, and remove from the feed items any listing shown as a
sponsored slot. A sponsored lookup failure SHALL NOT change the rest of the home page.

#### Scenario: Sponsored slot is shown on the home feed

- **WHEN** a guest opens `/` while an ACTIVE campaign exists whose slot is served for placement `home`
- **THEN** the feed section "Sản phẩm mới" contains a `sponsored-slot` with the text "Tài trợ" before its first organic card
- **VERIFIED BY**: `apps/buyer/src/features/home/blocks.test.tsx` `Sponsored slot is shown on the home feed`

#### Scenario: Home dedupes the sponsored listing

- **WHEN** the sponsored listing also occurs in the feed items
- **THEN** it appears once on the page, inside `sponsored-slot`
- **VERIFIED BY**: `apps/buyer/src/features/home/blocks.test.tsx` `Home dedupes the sponsored listing`

#### Scenario: Home slot failure does not break the feed

- **WHEN** the sponsored lookup fails or exceeds 150 ms
- **THEN** the feed renders its organic items and zero `sponsored-slot` elements, and the other home blocks still render
- **VERIFIED BY**: `apps/buyer/src/features/home/blocks.test.tsx` `Home slot failure does not break the feed`

### Requirement: A click on a sponsored slot is charged once and never blocks navigation

A click or auxiliary click on an anchor inside a sponsored slot SHALL send its impression token once to
`POST /api/ads/click`, which SHALL call `SponsoredService.RecordAdClick` and answer 204 whether or not a charge was
booked. The anchor SHALL navigate to `/listing/[id]` through a plain link; the frontend SHALL NOT charge on render,
prefetch or any GET request.

#### Scenario: Click charges the campaign once and opens the listing

- **WHEN** a buyer clicks the sponsored slot of campaign C (bid 1 000, budget remaining 5 000) on `/search`
- **THEN** the browser lands on `/listing/<L>` and C's spent equals 1 000 (remaining 4 000) when read back through `ListMyAdCampaigns`
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/buyer_sponsored_slots.feature` `Click charges the campaign once and opens the listing`

#### Scenario: Second click on the same slot charges nothing

- **WHEN** the buyer returns to the same results page without reloading and clicks the same slot again
- **THEN** C's spent is still 1 000 and the navigation to `/listing/<L>` still works
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/sponsored_click_test.go` `TestConcurrentClicksSameTokenChargeOnce`

#### Scenario: Rendering the page charges nothing

- **WHEN** a visitor loads `/search?category=<c>` with a sponsored slot and never clicks
- **THEN** C's spent stays 0 and `RecordAdClick` is not called
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/buyer_sponsored_slots.feature` `Click charges the campaign once and opens the listing`

#### Scenario: Sponsored slot: a seller clicking their own ad is not charged

- **WHEN** the seller who owns C is logged in, opens `/search?category=<c>` and clicks the sponsored slot
- **THEN** the navigation to `/listing/<L>` works and C's spent stays 0
- **VERIFIED BY**: `contexts/growth/promotion/internal/sponsored/sponsored_click_test.go` `TestRecordClickOwnSellerNotCharged`, `edge/gateway/internal/edge/promotion_sponsored_click_test.go` `TestRecordAdClickForwardsPrincipal`

#### Scenario: Click beacon fires once per gesture and does not prevent navigation

- **WHEN** a user clicks, or middle-clicks, an anchor inside a `sponsored-slot` once
- **THEN** exactly one beacon with that slot's token is sent and the click event is not default-prevented
- **VERIFIED BY**: `apps/buyer/src/features/ads/SponsoredClickGuard.test.tsx` `sends one beacon and keeps default navigation`

#### Scenario: Click on an organic card sends no beacon

- **WHEN** a user clicks an anchor in `search-results` that is not inside a `sponsored-slot`
- **THEN** no request is sent to `/api/ads/click`
- **VERIFIED BY**: `apps/buyer/src/features/ads/SponsoredClickGuard.test.tsx` `organic clicks send no beacon`

#### Scenario: Click route rejects a malformed body

- **WHEN** `POST /api/ads/click` receives an empty body, a missing token, a token over 256 characters or a token with characters outside the allowed set
- **THEN** it responds 400 and `RecordAdClick` is not called
- **VERIFIED BY**: `apps/buyer/src/app/api/ads/click/route.test.ts` `rejects malformed bodies with 400`

#### Scenario: Click route hides the billing outcome

- **WHEN** `RecordAdClick` returns `charged = false` or fails with an error for a well-formed token
- **THEN** `POST /api/ads/click` still responds 204 with an empty body
- **VERIFIED BY**: `apps/buyer/src/app/api/ads/click/route.test.ts` `answers 204 for charged, uncharged and failed calls`

#### Scenario: Click route forwards the session and does not log ids

- **WHEN** a logged-in buyer's click reaches `POST /api/ads/click`
- **THEN** `RecordAdClick` is called with the session bearer token, and the log line contains only the outcome class and none of the token, listing id or user id
- **VERIFIED BY**: `apps/buyer/src/app/api/ads/click/route.test.ts` `forwards session and logs outcome class only`

#### Scenario: GET on the click route is not allowed

- **WHEN** a client sends `GET /api/ads/click?token=x`
- **THEN** the response is 405 and `RecordAdClick` is not called
- **VERIFIED BY**: `apps/buyer/src/app/api/ads/click/route.test.ts` `GET is rejected with 405`

### Requirement: Gateway wrapper maps slots and swallows failures

`src/lib/gateway/promotion.ts` SHALL expose `listSponsoredSlotSet` mapping `ListSponsoredSlotsResponse.slots` to
`{ listingId, campaignId, impressionToken }` with the request fields `placement`, `categoryId` and `limit`, and
SHALL return an empty list on any error; and `recordAdClick` SHALL call `RecordAdClick` with the token.

#### Scenario: Slots are mapped from the response

- **WHEN** the response holds 2 slots with listing, campaign and token values
- **THEN** the wrapper returns 2 entries with the same values in the same order and sent placement, category and limit as given
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/promotion.test.ts` `listSponsoredSlotSet maps slots`

#### Scenario: A failing call returns no slots

- **WHEN** the underlying RPC rejects with UNAVAILABLE
- **THEN** the wrapper resolves to an empty list and does not throw
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/promotion.test.ts` `listSponsoredSlotSet returns empty on error`

### Requirement: Home page shows no flash sale without a campaign source

The home page SHALL show a flash sale only from real campaign data (listings, a real end time and real sold and stock figures). While no backend source lists a campaign, `FlashSaleBlock` SHALL render nothing.

#### Scenario: No campaign data means no fake countdown or sold bar

- **WHEN** the home page is rendered without a flash-sale campaign from the gateway
- **THEN** no flash-sale heading, no countdown, no "% sold" bar and no discount badge are present
- **VERIFIED BY**: `apps/buyer/src/features/home/blocks.test.tsx` `FlashSaleBlock renders nothing without a real campaign source`

### Requirement: Screens load their listing cards with one call

A screen that knows listing ids SHALL read the listings with `BatchGetListings`, once for up to 100 distinct ids, and SHALL NOT
call `GetListing` per id. It SHALL make no call when there is no id. Every screen SHALL keep the order of its ids, skip
a listing that is missing from the answer, and keep its failure behaviour: a failed read hides the sponsored slots, the
featured listings and the recently viewed row, shows the listing id instead of a title on the seller's screens, and fails the
search, the favourites and the notifications page.

#### Scenario: A page of search results reads its cards once

- **WHEN** a search returns a page of 24 hits, one of which no longer exists
- **THEN** one `BatchGetListings` call is made with the 24 ids and no `GetListing` call, and the 23 cards keep the order of the hits
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/search.test.ts` `reads the cards of a page of 24 hits with one batch call`

#### Scenario: Ids are cleaned and split

- **WHEN** a screen asks for no id, for a repeated id, or for 101 ids
- **THEN** no call, one call with the id once, and two calls of 100 and 1 ids are made, and the results are merged
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/listings.test.ts` `getListings makes no call without ids`, `apps/buyer/src/lib/gateway/listings.test.ts` `getListings sends each id once and splits 101 ids into two calls`, `apps/seller/src/lib/gateway/listings.test.ts` `getListings sends each id once and splits 101 ids into two calls`

#### Scenario: The buyer's other screens read their cards once

- **WHEN** recommendations, favourites, a shop's featured listings, alert subscriptions, sponsored slots and recently viewed listings are shown
- **THEN** each makes one batch call for all its ids
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/recommendations.test.ts` `hydrates all ids with one batch call`, `apps/buyer/src/app/(shop)/favorites/page.test.tsx` `reads the favourites of a page with one batch call`, `apps/buyer/src/app/(shop)/shop/[id]/page.test.tsx` `[Featured listings appear first in the chosen order] fetches only featured ids missing from the shop listing`, `apps/buyer/src/app/(shop)/notifications/page.test.tsx` `reads the titles of all alert subscriptions with one batch call`, `apps/buyer/src/features/ads/data.test.ts` `reads the listings of all slots with one batch call`, `apps/buyer/src/features/home/blocks.test.tsx` `RecentlyViewedRow reads its listings with one batch call and keeps their order`

#### Scenario: The seller's screens read their titles once

- **WHEN** the ads, shop profile and flash-sale pages show the titles of several listings
- **THEN** each makes one batch call, and shows the listing id when the read fails
- **VERIFIED BY**: `apps/seller/src/app/seller/ads/page.test.tsx` `reads the titles of a page of campaigns with one batch call`, `apps/seller/src/app/seller/shop/page.test.tsx` `reads the titles of the featured listings with one batch call`, `apps/seller/src/app/seller/marketing/page.test.tsx` `reads the titles of all campaigns with one batch call`, `apps/seller/src/app/seller/marketing/page.test.tsx` `Listing title lookup failure does not hide the row: the listing id stands in for the title`

#### Scenario: A failed read hides only its own block

- **WHEN** the batch read fails while the home page or a shop page loads
- **THEN** recently viewed and the sponsored slots are not rendered, the shop page shows its other listings, and nothing else changes
- **VERIFIED BY**: `apps/buyer/src/features/home/blocks.test.tsx` `RecentlyViewedRow survives a listing-service outage (hides, never throws)`, `apps/buyer/src/features/ads/data.test.ts` `a failed listing read returns no slots`, `apps/buyer/src/app/(shop)/shop/[id]/page.test.tsx` `[A storefront outage does not break the page] renders when a featured fetch rejects`

### Requirement: A favorite heart shows what is saved and answers honestly

A favorite button SHALL show whether the signed-in buyer saved the listing. The app SHALL read the saved ids once after a
page is shown, up to 500, and make no call per card and none for a guest. It SHALL tell success only after the server
answered, and SHALL put the heart back when the call fails. The button SHALL be at least 44 px to touch and carry the
state in `aria-pressed`, with the name "Yêu thích" or "Bỏ thích".

#### Scenario: A saved listing has a full heart

- **WHEN** a signed-in buyer opens a page with cards of a listing that he saved and of one that he did not
- **THEN** the saved ids are read once after the page is shown, the heart of the saved one is full with `aria-pressed="true"` and the name "Bỏ thích", and the other one is empty with the name "Yêu thích"
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `fills the hearts of saved listings with one read for the page`; `e2e/tests/e2e/features/engagement/favourite_hearts.feature` `A saved listing has a full heart and a click empties it`

#### Scenario: The read of saved ids stops at 500

- **WHEN** a buyer has saved more than 500 listings
- **THEN** the ids are read in pages of 100 and the reading stops at 500
- **VERIFIED BY**: `apps/buyer/src/features/engagement/actions.test.ts` `walks the cursor in pages of 100 until the last one`; `apps/buyer/src/features/engagement/actions.test.ts` `stops at 500 ids`

#### Scenario: A heart works before the ids are known

- **WHEN** a buyer clicks a heart while the saved ids are not yet read
- **THEN** the heart carries no `aria-pressed` before the click and the listing is saved
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `is neutral until the ids are known and still saves on a click`

#### Scenario: A failed read leaves the hearts empty

- **WHEN** the read of the saved ids fails
- **THEN** the hearts are empty and no error is shown
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `leaves hearts empty and says nothing when the read fails`

#### Scenario: A guest who clicks a heart goes to the login

- **WHEN** a guest clicks a heart
- **THEN** he goes to the login with the current page as return address, no toast is shown, and no read or write of favorites is made
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `sends a guest to the login, without a read, a call or a toast`; `e2e/tests/e2e/features/engagement/favourite_hearts.feature` `A guest who clicks a heart signs in and comes back`

#### Scenario: All hearts of a listing change at once

- **WHEN** a buyer clicks one of two hearts of one listing
- **THEN** both change at once and take no second click, and the success toast appears only after the answer
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `changes all hearts of a listing at once and tells success after the answer`

#### Scenario: A failed save puts the hearts back

- **WHEN** the call of a heart fails
- **THEN** every heart of the listing goes back, a message in place is shown and no success toast
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `goes back in every heart when the call fails`; `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `puts back what the heart was, so that later ids still decide`

#### Scenario: The product page starts from its server value

- **WHEN** the product page renders a listing that the server says is saved
- **THEN** its heart is full, and the other hearts of that listing are full too; when the server cannot read it, the saved ids decide
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `starts the product page from its server value and shares it`; `apps/buyer/src/lib/gateway/engagement.test.ts` `isFavorite says nothing when the call fails`

#### Scenario: The favourites page starts full

- **WHEN** the buyer opens `/favorites`, or one of its collections
- **THEN** every heart of `/favorites` is full at once, and a heart of a collection item that is not saved is empty
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/favorites/page.hearts.test.tsx` `starts every heart full`; `apps/buyer/src/app/(shop)/favorites/page.hearts.test.tsx` `does not claim a heart for an item of a collection`; `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `starts full every heart of a listing the page names as saved`

#### Scenario: Another account sees none of the hearts

- **WHEN** the session of one buyer ends in a tab that showed his hearts
- **THEN** the hearts are empty, and a late answer for that buyer changes no heart of the next one
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `forgets the hearts of one account when another signs in`; `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `drops a late answer of the account that left`

#### Scenario: A heart is large enough to touch

- **WHEN** a heart is rendered
- **THEN** its button is at least 44 px high and wide
- **VERIFIED BY**: `apps/buyer/src/features/engagement/FavoritesProvider.test.tsx` `is at least 44 px to touch`
