## ADDED Requirements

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

## MODIFIED Requirements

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
