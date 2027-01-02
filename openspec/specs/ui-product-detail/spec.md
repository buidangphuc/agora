# ui-product-detail Specification

## Purpose
Defines the product detail page `/listing/[id]` and the shop header card shared with `/shop/[id]` in
`buyer`, following the Ant Design Pro Profile › Basic Profile template and composed only from the core
UI components (`ui-components`).

## Requirements

### Requirement: Page anatomy follows Basic Profile

`/listing/[id]` SHALL render, in order: a `Breadcrumb` (Trang chủ › category › listing title) and a header
`Card` containing the `ImageGallery` and the info column (title as `<h1>`, rating row, `PriceTag`, variants,
quantity, purchase actions, collection/alert/share actions); a `ShopHeaderCard`; a body with an anchor nav and
three stacked, always-visible sections "Chi tiết" (`#specs`), "Đánh giá" (`#reviews`) and "Hỏi đáp" (`#qa`);
and the similar-items row. The page SHALL NOT use content `Tabs`. The "Chi tiết" section SHALL contain a
`Descriptions` specs block (category, stock, ship-from, selected-variant SKU when present) followed by the
description text. The page SHALL be composed only from core components, with a type scale of 12/14/16/20/24px
and brand colour used only for `Mua ngay`, `PriceTag`, real discount badges and the active variant accent.

#### Scenario: Desktop layout shows the header card above the sections

- **WHEN** a buyer opens a published listing at a 1280px-wide viewport
- **THEN** the breadcrumb, the gallery and the info column side by side, the shop header card, the anchor nav
  with the specs, reviews and Q&A sections, and the similar-items row appear in that vertical order, and exactly one `<h1>` contains the listing title
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `has exactly one h1 with the title, in the order breadcrumb, header, shop card, anchor nav, sections`; `apps/buyer/src/app/(shop)/listing/[id]/streaming.test.tsx` `gallery and info are columns of one grid`; `apps/buyer/src/app/(shop)/listing/[id]/streaming.test.tsx` `the similar-items row follows the Q&A`

#### Scenario: Specs render in a Descriptions block

- **WHEN** the buyer views the "Chi tiết" section of a listing with stock 12 and a category
- **THEN** a `Descriptions` block lists "Kho hàng: 12 sản phẩm" and the category, followed by the description
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `renders stock and category in a Descriptions block followed by the description`

#### Scenario: No raw values or off-scale type

- **WHEN** the token lint (`fe-checks tokens`) runs over the files of this change
- **THEN** it reports no raw hex value, no arbitrary pixel value and no `text-[9px]`/`text-[10px]`/`text-[11px]`
- **VERIFIED BY**: `apps/buyer/src/lib/check-tokens.test.ts` `finds no violation in the current source tree`

### Requirement: The page shows only real data

The PDP SHALL NOT display values that have no data source. The rating and review count SHALL come from the
listing rating summary; with zero reviews it SHALL show "Chưa có đánh giá" without stars, and no sold count
SHALL be shown anywhere. A strike-through price and a discount badge SHALL appear only when an active
flash-sale campaign provides a sale price (never computed from the price alone). The "Mall" badge (no title-
or price-based heuristic), sold count, voucher chips, shop stats, response rate and "Online" time SHALL NOT be
rendered. A block with no real data SHALL be hidden.

#### Scenario: A listing with no reviews and no sale shows no invented numbers

- **WHEN** the buyer opens a listing with zero reviews that is not on flash sale
- **THEN** the rating row reads "Chưa có đánh giá", no strike-through price and no "% GIẢM" badge exist, and
  the text "Đã Bán", "Mall" and "Official Store Partner" do not appear
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `shows no invented numbers for a listing with no reviews and no sale`

#### Scenario: A listing with no reviews shows no rating stars and no sold count

- **WHEN** the buyer opens a listing with zero reviews
- **THEN** no star `Rate` is rendered for the listing, the text "Chưa có đánh giá" is shown, and no sold count
  ("Đã bán") appears in the header or the shop card
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `shows no invented numbers for a listing with no reviews and no sale`

#### Scenario: Mall is never guessed

- **WHEN** the buyer opens a listing priced above 5,000,000 or whose title contains a brand keyword
- **THEN** no Mall badge is rendered

#### Scenario: A flash-sale listing shows the real discount

- **WHEN** the buyer opens a listing with an active flash-sale campaign
- **THEN** the strike-through shows the listing's regular price, the `PriceTag` shows the campaign sale price,
  and the discount badge percentage is computed from those two values
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `shows the real flash-sale discount: regular price struck through, sale price, computed percent`; `apps/buyer/src/app/(shop)/listing/[id]/streaming.test.tsx` `an active campaign renders the stock meter with its price, cap and remaining`; `contexts/growth/promotion/internal/flashsale/flashsale_test.go` `TestGetActiveFlashSaleWindow`; `apps/buyer/src/lib/gateway/promotion.contract.test.ts` `getActiveFlashSale maps a generated campaign`; `contexts/growth/promotion/internal/rpc/card_contract_test.go` `TestGetActiveFlashSaleAnswersCampaignFields`

### Requirement: ImageGallery has a fixed aspect and no layout shift

`ImageGallery` SHALL render the stage with `Image` in a fixed 1:1 box and a thumbnail strip of fixed 64px
`Image` boxes. Selecting a thumbnail (click, tap, or Enter/Space) SHALL swap the stage image without changing the
layout size; Left/Right arrow keys on a focused thumbnail SHALL move the selection; the selected thumbnail SHALL
carry `aria-current="true"`. The stage image SHALL load eagerly and thumbnails SHALL load lazily. A failed or
missing image SHALL render the `Image` fallback placeholder in the same box. When the selected variant has an
image, the gallery SHALL show it.

#### Scenario: Clicking a thumbnail changes the stage without shifting layout

- **WHEN** the buyer clicks the third thumbnail of a listing with 4 images
- **THEN** the stage shows the third image and the stage's bounding box is identical before and after
- **VERIFIED BY**: `apps/buyer/src/features/listing/ImageGallery.test.tsx` `swaps the stage image on a thumbnail click without changing the stage box`

#### Scenario: A missing image uses the fallback

- **WHEN** a listing has no `imageKeys` and no `imageUrl`
- **THEN** the stage renders the `Image` fallback placeholder in a 1:1 box and no external stock-photo URL is
  requested
- **VERIFIED BY**: `apps/buyer/src/features/listing/ImageGallery.test.tsx` `renders the Image fallback in the same 1:1 box when there are no images`

#### Scenario: Thumbnails are lazy and the stage is eager

- **WHEN** the page markup is rendered for a listing with 4 images
- **THEN** the stage `img` has no `loading="lazy"` and each thumbnail `img` has `loading="lazy"`
- **VERIFIED BY**: `apps/buyer/src/features/listing/ImageGallery.test.tsx` `loads the stage eagerly and the thumbnails lazily`

### Requirement: Variant selection lives in the URL and drives price and stock

`VariantSelector` SHALL render one `Radio` (button style) per variant, show out-of-stock variants as disabled
with an "Hết hàng" `Tag`, and on selection write `?variant=<id>` with `router.replace(..., { scroll: false })`
when the variant changes price or stock relative to the base listing. The server SHALL resolve the variant from
`searchParams` and derive the displayed price, stock line, SKU and gallery image from it. An unknown `variant`
id SHALL fall back to the first in-stock variant, else the first variant. Changing the variant SHALL reset the
quantity to 1.

#### Scenario: Selecting a variant with a different price updates the URL and the price

- **WHEN** the buyer selects variant "256GB" whose price differs from the base listing
- **THEN** the URL gains `?variant=<id of 256GB>` without a scroll jump or an extra history entry, the
  `PriceTag` shows the 256GB price, and the stock line shows that variant's stock
- **VERIFIED BY**: `apps/buyer/src/features/listing/VariantSelector.test.tsx` `writes ?variant= with replace and no scroll when price or stock differs`

#### Scenario: A shared variant URL restores the selection

- **WHEN** a buyer opens `/listing/<id>?variant=<id of 256GB>` directly
- **THEN** the 256GB radio is checked and the price, stock and SKU already show the 256GB values in the first
  server-rendered markup
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `shows the variant's price, stock and SKU in the first server render for ?variant=`

#### Scenario: An unknown variant id falls back safely

- **WHEN** a buyer opens `/listing/<id>?variant=does-not-exist`
- **THEN** the first in-stock variant is selected and the page renders without an error
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `falls back to the first in-stock variant for an unknown id`, `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `disables an out-of-stock variant with an Hết hàng tag`

#### Scenario: An out-of-stock variant cannot be chosen

- **WHEN** a variant has stock 0
- **THEN** its radio is disabled with `aria-disabled="true"`, shows an "Hết hàng" tag, and cannot be selected by
  click or keyboard
- **VERIFIED BY**: `apps/buyer/src/features/listing/VariantSelector.test.tsx` `disables an out-of-stock variant with an Hết hàng tag`

### Requirement: Purchase actions give pending, disabled and toast feedback

`PurchasePanel` SHALL render a `QuantityPicker` (min 1, max = selected variant stock), `Thêm vào giỏ` and
`Mua ngay` as `Button`s. Both buttons SHALL be disabled when the selected stock is 0; while an add request is
pending both SHALL be disabled and the clicked one SHALL show `isLoading` with its width preserved. The add SHALL
be a Server Action returning `{ ok, error?, data? }` that calls `revalidatePath`; success SHALL show a success
toast and fire `trackEcommerce("add_to_cart")` once, failure SHALL show a message in place and re-enable the
buttons. `Mua ngay` SHALL add the selected variant and quantity and then navigate to `/checkout`. The add SHALL
use the selected variant id, not the first variant.

#### Scenario: Add to cart shows pending then success

- **WHEN** the buyer clicks `Thêm vào giỏ` with quantity 2 on an in-stock variant
- **THEN** both buttons are disabled with `aria-busy="true"` on the clicked one while the action runs, then a
  success toast "Đã thêm 2 sản phẩm vào giỏ hàng" appears, the buttons re-enable and the cart counter increases
- **VERIFIED BY**: `apps/buyer/src/features/cart/PurchasePanel.test.tsx` `is pending (both buttons disabled, clicked one busy) then shows a success toast and fires add_to_cart once`; `apps/buyer/src/components/shell/ConsumerShell.counter.test.tsx` `the cart link shows the cart's item count`; `e2e/tests/e2e/features/journeys/buyer_full_funnel_journey.feature` `Complete buyer full funnel journey from search to checkout and GA4 purchase`

#### Scenario: Add to cart failure is reported and recoverable

- **WHEN** the add action returns `{ ok: false, error: "..." }`
- **THEN** a message in place with that message appears, no `add_to_cart` event is fired, and both buttons are
  enabled again
- **VERIFIED BY**: `apps/buyer/src/features/cart/PurchasePanel.test.tsx` `reports a failure with an error toast, fires no event and re-enables the buttons`, `apps/buyer/src/features/cart/actions.test.ts` `returns the error message when the gateway throws`

#### Scenario: Quantity cannot exceed stock

- **WHEN** the selected variant has stock 3 and the buyer presses "+" four times
- **THEN** the `QuantityPicker` value is 3 and the "+" control is disabled
- **VERIFIED BY**: `apps/buyer/src/features/cart/PurchasePanel.test.tsx` `cannot exceed the stock of the selected variant`

#### Scenario: Buy now adds the selected variant then goes to checkout

- **WHEN** the buyer selects variant "256GB", sets quantity 1 and clicks `Mua ngay`
- **THEN** the cart contains that listing with the 256GB variant id and the browser navigates to `/checkout`
- **VERIFIED BY**: `apps/buyer/src/features/cart/PurchasePanel.test.tsx` `Cart selection: Mua ngay opens checkout with the new line only - buy now navigates with the added line id`

#### Scenario: Out of stock disables both actions

- **WHEN** the selected variant has stock 0
- **THEN** `Thêm vào giỏ` and `Mua ngay` are disabled, a warning `Alert` "Phân loại này đã hết hàng" is shown,
  and the `QuantityPicker` is disabled
- **VERIFIED BY**: `apps/buyer/src/features/cart/PurchasePanel.test.tsx` `an out-of-stock variant disables both actions, the picker, and warns`, `apps/buyer/src/features/listing/domain/pdp.test.ts` `keeps an explicitly requested out-of-stock variant`

### Requirement: Mobile uses a sticky bottom buy bar

At viewport widths below 1024px the page SHALL render a `BuyBar` fixed to the bottom of the viewport (respecting
the safe-area inset) showing the current `PriceTag`, `Thêm vào giỏ` and `Mua ngay`, sharing the pending,
disabled and selected-variant state of the inline panel. The inline purchase action row SHALL be hidden at those
widths so only one set of purchase buttons is visible, and the page body SHALL reserve bottom padding equal to
the bar height so no content is covered. At 1024px and above the `BuyBar` SHALL NOT render.

#### Scenario: The buy bar is visible at 375px and tracks the variant

- **WHEN** a buyer opens a listing at a 375px-wide viewport and scrolls to the reviews section
- **THEN** the bottom bar remains visible with the selected variant's price, and clicking `Thêm vào giỏ` in the
  bar adds the item with the same pending and toast behaviour as the desktop button
- **VERIFIED BY**: `apps/buyer/src/features/cart/PurchasePanel.test.tsx` `reads the selected variant's price and the flash-sale price when there is one`; `apps/buyer/src/features/cart/PurchasePanel.test.tsx` `shares the pending state with the inline panel and adds the same way`; `e2e/tests/e2e/features/frontend/product_detail.feature` `Only one set of purchase buttons is visible per breakpoint`

#### Scenario: Only one set of purchase buttons is visible per breakpoint

- **WHEN** the viewport is 375px wide
- **THEN** exactly one visible `Thêm vào giỏ` button exists (in the bar); at 1280px exactly one exists (inline)
  and no bottom bar is rendered

#### Scenario: The bar covers no content

- **WHEN** the buyer scrolls to the bottom of the page at 375px
- **THEN** the last element of the page is fully visible above the buy bar

### Requirement: Detail content is stacked sections with an anchor nav

The body SHALL render the specs, reviews and Q&A as stacked, always-visible sections with the ids `specs`,
`reviews` and `qa`, preceded by an anchor nav containing links to `#specs`, `#reviews` and `#qa`. The anchor nav
SHALL be sticky on desktop (>=1024px) and SHALL scroll horizontally at 375px without wrapping; highlighting the
current section is optional. The page SHALL NOT use content `Tabs` and SHALL NOT keep tab state in the URL.
All three sections SHALL be present in the server markup; the reviews and Q&A lists SHALL stream in their own
`Suspense` boundaries.

#### Scenario: Anchor links point at the sections

- **WHEN** a buyer opens `/listing/<id>`
- **THEN** the anchor nav has links `#specs`, `#reviews` and `#qa`, each matching a section id present in the
  first server-rendered markup, and activating "Đánh giá" scrolls to `#reviews`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `has the anchor nav with links matching the always-rendered section ids and no tabs`

#### Scenario: The anchor nav is sticky on desktop only

- **WHEN** the page is rendered at 1280px and at 375px
- **THEN** the anchor nav is sticky at 1280px, and at 375px it is not sticky and scrolls horizontally without
  page overflow
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `has the anchor nav with links matching the always-rendered section ids and no tabs`

### Requirement: Reviews use Rate, a URL filter and pagination

The "Đánh giá" section SHALL show the average with a read-only `Rate`, the count, the star breakdown as `Progress`
bars, and filter controls for All and 5..1 stars that write `?rating=`. The list SHALL show each review with an
`Avatar`, a read-only `Rate`, the comment, photos as `Image` (fixed 64px box, lazy), the "Đã mua hàng" `Tag` when
verified, and a helpful button. The list SHALL be paginated at 10 per page with a link-based `Pagination`
(`?rpage=`). Marking a review helpful SHALL be a Server Action with pending state and a message in place on failure.
"Viết đánh giá" SHALL open the review `Modal` whose rating input is `Rate`; submit shows pending, then a success
toast and the new review after `revalidatePath`, or an inline `Alert` on error.

#### Scenario: Filtering by stars is shareable

- **WHEN** the buyer clicks "4 Sao" in the reviews section
- **THEN** the URL contains `rating=4`, only 4-star reviews are listed, and reloading the URL shows the same list
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `asks the server for the ?rpage page and ?rating filter instead of all reviews`

#### Scenario: A filter with no matches shows Empty with a way out

- **WHEN** no 2-star review exists and the buyer opens `?rating=2`
- **THEN** an `Empty` "Không có đánh giá 2 sao" with a `Xem tất cả` action is shown, and that action removes
  `rating` from the URL
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewList.test.tsx` `shows an Empty with a way out when no review matches the filter`

#### Scenario: Marking helpful is single-use and reports failure

- **WHEN** the buyer clicks `review-helpful` on a review and the action succeeds
- **THEN** the count increases by one and the button is disabled; if the action fails the count reverts and an
  message in place is shown
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewHelpfulButton.test.tsx` `bumps the count at once, takes the authoritative count and cannot be voted again`, `contexts/community/engagement/internal/engagement/review_test.go` `TestMarkHelpfulIdempotentPerUser`

#### Scenario: Reviews paginate at 10

- **WHEN** a listing has 23 reviews and the buyer opens `?rpage=3`
- **THEN** 3 reviews are listed and the `Pagination` marks page 3 as current
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewList.test.tsx` `renders the served page of 23 reviews: page 3 lists 3 and marks page 3 current`, `contexts/community/engagement/internal/store/pgtest_review_test.go` `TestPostgresListReviewsStableOrderOnTimestampTies`

#### Scenario: Submitting a review shows pending then success

- **WHEN** the buyer picks 5 stars in the `Rate` input, types a comment and submits the review modal
- **THEN** the submit button shows `isLoading` and the modal controls are disabled, then a success toast shows,
  the modal closes and the new review appears in the list
- **VERIFIED BY**: `apps/buyer/src/features/review/ReviewModal.test.tsx` `goes pending -> success: loading submit, disabled controls, then toast, onSuccess and close`; `apps/buyer/src/features/review/ReviewList.test.tsx` `badges verified and unverified reviews`; `contexts/community/engagement/internal/rpc/engagement_test.go` `TestCreateReviewVerifiedStored`; `e2e/tests/e2e/features/frontend/review_integrity_ui.feature` `Review from a completed order still works`

### Requirement: Q&A uses core components with action feedback

The "Hỏi đáp" section SHALL list questions and answers (`Avatar`, "Shop" `Tag` on shop replies) and keep the
`data-testid` values `qa-item`, `qa-answer`, `qa-ask-form`, `qa-login-prompt`, `qa-empty` and `qa-answer-toggle`.
Asking and answering SHALL be Server Actions returning `{ ok, error?, data? }` with `revalidatePath`, a pending
`Button isLoading`, a disabled submit while the text is empty or pending, a success toast, and on failure an
message in place plus an inline `Alert`. A logged-out visitor SHALL see a login prompt linking to
`/login?returnUrl=/listing/<id>`. With no questions the section SHALL show an `Empty` with an ask action.

#### Scenario: Asking a question shows pending and a toast

- **WHEN** a logged-in buyer types a question and submits
- **THEN** the submit button shows `isLoading`, then a success toast appears, the textarea clears and the
  question is listed

#### Scenario: Empty submit is blocked

- **WHEN** the question textarea is empty
- **THEN** the submit button is disabled and no request is made
- **VERIFIED BY**: `apps/buyer/src/features/listing/qa/QA.test.tsx` `disables submit while the text is empty and makes no request`

#### Scenario: A guest is prompted to log in

- **WHEN** a logged-out visitor views the Q&A section
- **THEN** `qa-login-prompt` is shown with a link to `/login?returnUrl=/listing/<id>` and no ask form renders
- **VERIFIED BY**: `apps/buyer/src/features/listing/qa/QA.test.tsx` `prompts a guest to log in with a returnUrl and renders no ask form`

### Requirement: AI review summary streams and hides gracefully

`AiReviewSummary` SHALL be rendered inside the "Đánh giá" section in a `Suspense` boundary with a `Skeleton` of the
card's height, and SHALL NOT delay the first byte of the page. When ai is unavailable, returns no summary,
or the listing has no reviews, the block SHALL render nothing (no error, no empty card, no layout gap).

#### Scenario: The summary does not block the page

- **WHEN** ai responds slowly (>2s) to SummarizeReviews
- **THEN** the page's header, price and actions are visible before the summary, and a `Skeleton` holds the
  summary's space until it resolves
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/streaming.test.tsx` `flushes header, price and actions while ai hangs`, `apps/buyer/src/features/review/AiReviewSummary.test.tsx` `sends the shared reviews to the summary call and renders the card`, `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `does not wait for the reviews (they stream in their own boundaries)`

#### Scenario: An unavailable AI service hides the block

- **WHEN** SummarizeReviews fails with UNAVAILABLE
- **THEN** the reviews section renders normally with no AI block, no error text and no leftover skeleton
- **VERIFIED BY**: `apps/buyer/src/features/review/AiReviewSummary.test.tsx` `renders nothing when the summary call rejects (ai UNAVAILABLE)`

### Requirement: The similar-items row streams, hides gracefully and keeps attribution

`RecommendationsRow` seeded with the current listing SHALL be rendered in a `Suspense` boundary with a
`Skeleton` row, SHALL render nothing when the recommendation call fails or returns no items, and SHALL continue
to render `ListingGrid` with `placementId="similar_items"` so impression and click events carry the same
placement attribution as before.

#### Scenario: A slow recommendation call does not block the page

- **WHEN** the recommendation service is slow
- **THEN** the page renders fully with a one-row `Skeleton` in the row's place and no layout shift when the
  cards arrive
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/streaming.test.tsx` `flushes header, price and actions while ai hangs`

#### Scenario: Unavailable recommendations are hidden

- **WHEN** the recommendation service returns UNAVAILABLE
- **THEN** the page renders without the "Gợi ý cho bạn" row and without an error state
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/tracking.test.tsx` `renders nothing when the recommendation service fails or returns no items`

### Requirement: ShopHeaderCard is shared by the PDP and the storefront

`ShopHeaderCard` SHALL render an `Avatar`, the name of the shop from `shop` (read by owner id; "Shop #" followed by the first 6 characters of the seller id only when the name is empty), a `Statistic` row with the shop rating from the shop
rating summary (keeping `data-testid="shop-rating-summary"`), and actions (`ChatWithSellerButton`, `Xem Shop` on
the PDP; `FollowSellerButton`, `ChatWithSellerButton` on the storefront). The PDP SHALL use `variant="compact"`;
`/shop/[id]` SHALL use `variant="hero"` with the banner and tagline of the shop when present. A link to the shop page SHALL use the shop id, and the owner id when there is no shop. The storefront price
sort tabs SHALL be driven by `?sort=price_asc|price_desc` (default: all). No fabricated rating, response-rate or
tenure value SHALL be rendered in either place.

#### Scenario: The shop card shows the real shop name

- **WHEN** the name of the seller's shop is "Cửa hàng Hoa Mai"
- **THEN** the PDP shop card and the storefront header show "Cửa hàng Hoa Mai" and not "Shop #"
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `renders the shop name from the shop-display-name contract in the shop card`; `apps/buyer/src/features/shop/ShopHeaderCard.test.tsx` `renders the shop name as the h1, the banner and tagline, and real stats`; `apps/buyer/src/app/(shop)/shop/[id]/page.test.tsx` `draws the shop id and keys the seller data by its owner`; `apps/buyer/src/lib/gateway/shops.test.ts` `makes one call for two sellers and maps names`

#### Scenario: An empty shop name falls back

- **WHEN** the seller has no shop or its name is empty
- **THEN** the shop card shows "Shop #" followed by the first 6 characters of the seller id
- **VERIFIED BY**: `apps/buyer/src/features/shop/ShopHeaderCard.test.tsx` `falls back to Shop # plus 6 characters for an empty or missing name`

#### Scenario: The PDP shop card links to the storefront

- **WHEN** a buyer clicks `Xem Shop` in the PDP shop card
- **THEN** the browser navigates to `/shop/<shop id>` whose header is the same component in hero variant
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `renders the shop name from the shop-display-name contract in the shop card`; `apps/buyer/src/features/shop/ShopHeaderCard.test.tsx` `renders the shop name as the h1, the banner and tagline, and real stats`

#### Scenario: Storefront sort is in the URL

- **WHEN** a buyer selects "Giá: Thấp đến Cao" on `/shop/<id>`
- **THEN** the URL contains `sort=price_asc` and the grid is ordered by ascending price; reloading keeps it
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/shop/[id]/page.test.tsx` `hands the ?sort= of the URL to the storefront view`

#### Scenario: A shop with no ratings shows an empty rating

- **WHEN** the seller has zero reviews
- **THEN** the shop card shows "Chưa có đánh giá" instead of "0.0 / 5.0"
- **VERIFIED BY**: `apps/buyer/src/features/shop/ShopHeaderCard.test.tsx` `shows Chưa có đánh giá, not 0.0 / 5.0, for a shop with no reviews`

### Requirement: Loading, not-found and error states

`/listing/[id]` SHALL have a `loading.tsx` rendering `Skeleton`s with the footprints of the breadcrumb, header
card, shop card and anchor nav. An unknown listing id (gateway NotFound) SHALL render a `Result` with status 404,
title "Không tìm thấy sản phẩm", a primary action "Về trang chủ" (`/`) and a secondary action "Tìm sản phẩm khác"
(`/search`), with HTTP status 404. Any other fetch failure SHALL render an error `Alert` with a "Thử lại" action
calling `reset()`.

#### Scenario: An unknown listing renders Result 404

- **WHEN** a buyer opens `/listing/does-not-exist`
- **THEN** the response status is 404 and the page shows the `Result` 404 with "Về trang chủ" and "Tìm sản phẩm
  khác" actions

#### Scenario: A gateway failure shows a recoverable error

- **WHEN** the listing fetch fails with a non-NotFound error
- **THEN** an error `Alert` with a "Thử lại" button is shown, and clicking it re-renders the route
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/listings.test.ts` `getListing rethrows non-NotFound errors`; `apps/buyer/src/app/(shop)/listing/[id]/layout.test.tsx` `a failed listing read rejects with its own error, not a 404`; `apps/buyer/src/app/(shop)/listing/[id]/page.test.tsx` `rejects with the error of a failed listing read`; `apps/buyer/src/app/(shop)/listing/[id]/states.test.tsx` `renders an error Alert whose Thử lại action calls reset()`; `apps/buyer/src/app/errorRetry.test.tsx` `route error boundaries: retry re-fetches server data`

#### Scenario: The loading skeleton matches the final layout

- **WHEN** the route is navigated to and `loading.tsx` is shown, then the page resolves
- **THEN** the gallery stage, title block and anchor nav keep the same top offsets and the measured layout shift is 0

### Requirement: Mutation actions follow the Server Action contract

Every mutation on the PDP (add to cart, mark helpful, create review, ask question, answer question) SHALL be a
Server Action returning `{ ok: boolean; error?: string; data?: T }` and calling `revalidatePath` for the affected
route. The existing `message` field MAY remain as a deprecated alias in this phase. Components SHALL read
`error` for failure text.

#### Scenario: A failed action returns a structured error

- **WHEN** `askQuestionAction` is called and the gateway rejects it
- **THEN** it resolves to `{ ok: false, error: <non-empty string> }` and does not throw
- **VERIFIED BY**: `apps/buyer/src/features/listing/qa/actions.test.ts` `returns the error message when the gateway throws`, `apps/buyer/src/features/listing/qa/QA.test.tsx` `reports a failure with an inline Alert, keeping the text`

#### Scenario: A successful mutation revalidates the page

- **WHEN** `markReviewHelpfulAction` succeeds for listing `L`
- **THEN** it resolves to `{ ok: true }` and `revalidatePath` was called with `/listing/L`
- **VERIFIED BY**: `apps/buyer/src/features/review/actions.test.ts` `returns the new count and revalidates the listing page`

### Requirement: Existing tracking hooks keep firing

The redesign SHALL NOT alter `TrackView`, `TrackLink`, `TrackImpression`, `AnalyticsProvider`, the
`placementId` attribution on the similar-items row, or the `trackEcommerce` events. Opening a PDP SHALL still
fire exactly one `view_item` event with the listing id and path; cards in the similar-items row SHALL still fire
an impression with `placementId="similar_items"`, `position` and any `impressionId`/`modelVersion`, and a
click on one SHALL still fire `select_item` with the same attribution; a successful add to cart SHALL still fire
one `add_to_cart` with the same payload shape.

#### Scenario: One view event per PDP load

- **WHEN** a buyer opens a listing and then switches variants and uses the anchor nav
- **THEN** exactly one `view_item` event for that listing was sent, and variant changes and anchor navigation sent none
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/tracking.test.tsx` `fires exactly one view_item on load, none on a variant change or anchor navigation`

#### Scenario: Similar-item impression and click keep attribution

- **WHEN** the similar-items row scrolls into view and the buyer clicks the second card
- **THEN** impressions with `placementId="similar_items"` and positions 1..n were sent, and a `select_item`
  with `placementId="similar_items"` and `position=2` was sent before navigation
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/tracking.test.tsx` `fires select_item with the placement and position when a card is clicked`, `apps/buyer/src/app/(shop)/listing/[id]/tracking.test.tsx` `fires impressions at positions 1..n`

#### Scenario: Add to cart event is unchanged

- **WHEN** the buyer adds quantity 2 of a listing priced 100000
- **THEN** one `add_to_cart` event is sent with `value=200000`, `currency="VND"` and the item's id, name, price,
  quantity and category
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/listing/[id]/tracking.test.tsx` `sends one add_to_cart with the same payload shape: value, VND, item id, name, price, quantity, category`

### Requirement: The page streams to the end

`/listing/[id]` SHALL stream its whole HTML document, closing `</html>` and including the "Đánh giá" (`#reviews`)
and "Hỏi đáp" (`#qa`) sections, whatever the size of the listing's content. The React server renderer vendored by
Next SHALL carry the upstream fix facebook/react#34694, which detaches a Suspense boundary from its segment once the
boundary is written, so a boundary whose fallback segment is still suspended is never flushed a second time.

#### Scenario: The page streams to the end whatever the description length

- **WHEN** a visitor requests the product pages of one seller's published listings whose descriptions are 1 to 40
  characters long
- **THEN** every response completes with the whole HTML document, including the reviews and Q&A sections, and
  not one is cut off before `</html>` (no "failed to pipe response" error)
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/product_detail_ui.feature` `The page streams to the end whatever the description length`

### Requirement: The flash-sale banner never invents a sold-out sale

The live flash-sale banner of the PDP SHALL show the remaining stock that the promotion service reported last. When a stock
lookup fails, the banner SHALL keep the last known count and SHALL ask again at the next poll. It SHALL show "ĐÃ BÁN HẾT" only
when the campaign of the page or a successful lookup says that nothing is left.

#### Scenario: A failed lookup keeps the last known stock

- **WHEN** a lookup reports 6 of 10 left and the next lookup fails
- **THEN** the banner still shows "Còn 6 sản phẩm" and not "ĐÃ BÁN HẾT", and a later successful lookup of 5 shows "Còn 5 sản phẩm"
- **VERIFIED BY**: `apps/buyer/src/features/listing/LiveFlashSaleStock.test.tsx` `keeps the last known stock while the lookup fails and recovers after it`, `apps/buyer/src/features/listing/LiveFlashSaleStock.test.tsx` `keeps the stock of the page when the first lookup fails`

#### Scenario: A reported zero is sold out

- **WHEN** a lookup reports 0 left
- **THEN** the banner shows "ĐÃ BÁN HẾT" and "Còn 0 sản phẩm"
- **VERIFIED BY**: `apps/buyer/src/features/listing/LiveFlashSaleStock.test.tsx` `shows sold out when the service reports no stock left`

### Requirement: The AI review summary shows its sentiment in Vietnamese

`AiReviewSummary` SHALL show the sentiment of the summary as a Vietnamese label, with a different colour for each value. It SHALL
show no label for an unspecified sentiment or a value that the app does not know.

#### Scenario: Every sentiment has a Vietnamese label

- **WHEN** the summary is positive, mixed, neutral or negative
- **THEN** the label is "Tích cực", "Trái chiều", "Trung lập" or "Tiêu cực", each in its own colour
- **VERIFIED BY**: `apps/buyer/src/features/review/AiReviewSummary.test.tsx` `has a Vietnamese label for every value of the contract`

#### Scenario: An unknown sentiment has no label

- **WHEN** the summary has no sentiment, or one that this build does not know
- **THEN** the card shows no sentiment label
- **VERIFIED BY**: `apps/buyer/src/features/review/AiReviewSummary.test.tsx` `shows no label without a sentiment or for a value it does not know`

### Requirement: The product page names the limit per buyer

The flash-sale banner SHALL show "Tối đa N sản phẩm mỗi người" for a campaign with a limit, and no such text for one without.

#### Scenario: Flash buyer limit: The banner shows the limit
- **WHEN** a visitor opens a listing on a sale with limit 2, and one on a sale without a limit
- **THEN** only the first page shows "Tối đa 2 sản phẩm mỗi người"
- **VERIFIED BY**: `apps/buyer/src/features/listing/LiveFlashSaleStock.limit.test.tsx` `names the limit per buyer only when the campaign has one`

### Requirement: The product page states the real return window

The product page SHALL state "15 ngày trả hàng", the return window that `order` applies by default (`RETURN_WINDOW` 360h), and SHALL NOT state another number of days. A test SHALL fail when the text and the default of `order` differ.

#### Scenario: Return window: The page and the system agree
- **WHEN** the product page is rendered and the default of `RETURN_WINDOW` is read from the source of `order`
- **THEN** both are 15 days
- **VERIFIED BY**: `apps/buyer/src/domain/returnWindow.contract.test.ts` `the page states the return window of order`

#### Scenario: Return window: An unreadable default is an error
- **WHEN** the default of `RETURN_WINDOW` cannot be found in the source of `order`
- **THEN** the test fails instead of passing without a comparison
- **VERIFIED BY**: `apps/buyer/src/domain/returnWindow.contract.test.ts` `a missing default fails`
