# ui-seller Specification

## Purpose
Defines the seller cockpit of `buyer` (`/seller/**`, `/sell`): shell, page anatomy per Ant Design Pro
template, URL state, mutation feedback, loading/empty/error states and responsive behaviour, composed only
from the `ui-components` set and the agora tokens.

## Requirements

### Requirement: SellerLayout provides a collapsible sidebar and a mobile Drawer

`/seller/**` SHALL render inside `SellerLayout` with the shared `WorkNav`. From 768px it SHALL show a side menu that
stays in view, with the groups "Bán hàng", "Sản phẩm", "Khuyến mãi", "Tiền và báo cáo" and "Gian hàng" under the link to the overview, each
link named as the title of its page, `aria-current="page"` on the longest matching path (the edit and reviews pages of a
listing count as the product list), a toggle that folds it, and a shop card (`Avatar`, the real shop display name, `Tag`;
"Shop #" followed by the first 6 characters of the seller id only when the name is empty). The folded state SHALL be kept in a
cookie and drawn by the server. Without that cookie the menu SHALL fold between 768px and 1023px once the page runs. Below 768px it SHALL show a top bar with a menu button that opens the same groups in a
`Drawer`; the Drawer SHALL close on a link, on a route change and on Escape and return focus to the menu button. A principal without
`listing.write` SHALL see a `Result` (403) with a recovery link to `/`, not the cockpit; an unauthenticated visitor SHALL
be redirected to `/login`.

#### Scenario: Sidebar collapses on desktop

- **WHEN** a seller at a 1280px viewport clicks the collapse toggle
- **THEN** the menu becomes narrow, labels are hidden but each link keeps an accessible name, and the
  content area expands
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerShell.test.tsx` `folds, keeps accessible link names and remembers the choice in a cookie`

#### Scenario: A tablet starts with the folded menu

- **WHEN** a seller without a stored choice opens a page at a 768px viewport
- **THEN** the menu is folded
- **VERIFIED BY**: `apps/seller/src/app/seller/layout.test.tsx` `folds the menu below lg when no choice is stored`

#### Scenario: A route change closes the Drawer

- **WHEN** the page changes while the Drawer is open, without a menu link
- **THEN** the Drawer is closed
- **VERIFIED BY**: `packages/web/ui/src/adapters/WorkNav.test.tsx` `closes the drawer on a route change and does not reopen on the way back`

#### Scenario: Navigation opens as a Drawer at 375px

- **WHEN** a seller at a 375px viewport taps the menu button
- **THEN** a Drawer (`role="dialog"`) lists the seller links, the sidebar is not rendered inline, and
  choosing "Quản lý đơn hàng" navigates to `/seller/orders` and closes the Drawer
- **VERIFIED BY**: `apps/seller/src/app/seller/layout.test.tsx` `replaces the sidebar with a menu button and its drawer below the md breakpoint`; `apps/seller/src/features/seller/SellerShell.test.tsx` `opens the navigation in a dialog and closes it on a link and on Escape`

#### Scenario: Shop card shows the real shop name

- **WHEN** the seller's shop display name is "Cửa hàng Hoa Mai"
- **THEN** the sidebar shop card shows "Cửa hàng Hoa Mai" and not "Shop #"
- **VERIFIED BY**: `apps/seller/src/app/seller/layout.test.tsx` `shows the real shop name on the shop card`

#### Scenario: Empty shop name falls back

- **WHEN** the shop display name is empty
- **THEN** the shop card shows "Shop #" followed by the first 6 characters of the seller id
- **VERIFIED BY**: `apps/seller/src/app/seller/layout.test.tsx` `falls back to Shop #`

#### Scenario: Active route is announced

- **WHEN** the seller is on `/seller/wallet`
- **THEN** only the "Ví người bán" link has `aria-current="page"`
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerShell.test.tsx` `marks only the current route with aria-current=page`

#### Scenario: Missing scope shows a recovery Result

- **WHEN** a logged-in buyer without `listing.write` opens `/seller`
- **THEN** a `Result` explains the seller role is required and offers a link back to `/`
- **VERIFIED BY**: `apps/seller/src/app/seller/layout.test.tsx` `[Users UI: Seller layout shows the seller-account notice to a buyer] shows onboarding in place for a buyer`

### Requirement: The Workplace dashboard shows KPIs, quick actions and recent orders

`/seller` SHALL render (Dashboard › Workplace): a `PageHeader` with the title and a single
primary "Thêm sản phẩm" `Button`; a `Statistic` row (total products, published, low stock <= 5, open orders);
a quick-actions `Card` linking to new product, orders, wallet, ads and bundles; a recent-orders `Table` (up to
5, linking to `/seller/orders/[id]`). The product table SHALL NOT be on this page. The page SHALL be a server component; no
hard-coded metric values are allowed, and a KPI whose data source fails or does not exist SHALL be hidden
rather than shown as a placeholder value.

#### Scenario: KPI row reflects the seller's data

- **WHEN** a seller with 3 published listings, one of them with stock 2, opens `/seller`
- **THEN** the KPI row shows total 3, published 3 and low stock 1, derived from the fetched data
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `[KPIs of a large catalogue] shows counted totals and the to-ship count from status_counts`; `apps/seller/src/features/seller/domain/kpi.test.ts` `[KPI row reflects the seller's data] low stock counts first-page listings with stock of 5 or less`

#### Scenario: A KPI without a source is hidden, not zeroed

- **WHEN** the call that feeds a KPI (for example open orders) fails
- **THEN** that `Statistic` cell is not rendered, no placeholder `0` appears in its place, and the other KPIs
  still render
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `[Orders source down degrades only its blocks] orders failure keeps the listing KPIs`

#### Scenario: No hard-coded metric values

- **WHEN** the Workplace is rendered with an empty gateway response
- **THEN** every `Statistic` shows a value derived from that response (total products 0 only because zero
  listings were returned) and no fixed number from source code
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `derives zero values from empty responses`

#### Scenario: Quick actions navigate

- **WHEN** the seller activates "Ví người bán" in quick actions
- **THEN** the browser navigates to `/seller/wallet`
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `quick actions link to the other seller areas`

#### Scenario: Seller with no orders sees an Empty in recent orders

- **WHEN** the seller has no orders
- **THEN** the recent-orders block shows an `Empty` with a link to `/seller/new`, not a blank area
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `shows an Empty with a link when the seller has no orders`

### Requirement: Product and order tables follow Table List with filters in the URL

The product table on `/seller/products` and the order table on `/seller/orders` SHALL read their state from
`searchParams` (`/seller/products`: `q`, `status`, `page`; `/seller/orders`: `status`, `q`, `page`), render a `Table`
with row keys and a `Pagination` (links) whose page size is 20, and keep filters, tab and page across reload
and browser back/forward. Invalid parameter values SHALL fall back to defaults. Filter changes SHALL reset
`page` to 1. The filter bar (debounced search input) and the quick edit of the product table are the only
client islands on the lists; the tables and the pagination are server-rendered.

#### Scenario: Search is reflected in the URL

- **WHEN** the seller types "iphone" in the product search box on `/seller/products`
- **THEN** the URL becomes `/seller/products?q=iphone` (page reset), and the table shows only matching rows
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerFilterBar.test.tsx` `debounces typing into a single router.replace with the page reset`

#### Scenario: Order status tab is a link and survives reload

- **WHEN** the seller selects the "Đang giao hàng" tab on `/seller/orders` and reloads the page
- **THEN** the URL still contains `status=` for that tab, the same tab is selected, and only shipped orders
  are listed
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `Changing tab or search resets the position: tab links carry neither cursor nor page`

#### Scenario: Pagination moves between pages

- **WHEN** a seller with 45 listings opens `/seller/products?page=2`
- **THEN** rows 21-40 are shown, `Pagination` marks page 2 current (`aria-current="page"`), and Previous and
  Next links point at `page=1` and `page=3`
- **VERIFIED BY**: `apps/seller/src/app/seller/products/page.test.tsx` `[Next product page uses the cursor] page 1 links Trang sau with the returned cursor and page=2`, `apps/seller/src/features/seller/SellerPagination.test.tsx` `Next page uses the returned cursor: page 2 shows Trang đầu without cursor and Trang 2`

#### Scenario: Invalid page falls back

- **WHEN** the seller opens `/seller/products?page=abc` or `/seller/products?status=bogus`
- **THEN** the page renders page 1 with the default status, with no error
- **VERIFIED BY**: `apps/seller/src/app/seller/products/page.test.tsx` `falls back to defaults for invalid page and status`

#### Scenario: No match shows Empty with a clear action

- **WHEN** a filter matches no rows
- **THEN** the table shows an `Empty` ("Không có kết quả") with a "Xóa bộ lọc" link to the unfiltered route
- **VERIFIED BY**: `apps/seller/src/app/seller/products/page.test.tsx` `offers clearing the filter when a search matches no product`

### Requirement: Deleting a listing uses a confirm Modal with pending and toast feedback

The row action "Xóa" SHALL open a `Modal` (`role="dialog"`, `aria-labelledby`) naming the listing and stating
the action cannot be undone, with a cancel `Button` and a danger confirm `Button`. While `deleteListingAction`
is pending the confirm button SHALL be `isLoading` and disabled, and the cancel/close controls disabled. On
`{ ok: true }` the Modal closes, the row disappears (`revalidatePath("/seller")`) and a success toast shows;
on `{ ok: false, error }` the Modal stays open with an `Alert` and no toast. The native `confirm()` SHALL
NOT be used.

#### Scenario: Delete requires confirmation

- **WHEN** the seller activates "Xóa" on a row
- **THEN** a Modal opens focused on the cancel button and the listing is not deleted until the seller confirms
- **VERIFIED BY**: `apps/seller/src/features/listing/DeleteListingModal.test.tsx` `asks for confirmation, focused on Cancel, and deletes nothing yet`

#### Scenario: Confirm shows pending then success

- **WHEN** the seller confirms deletion
- **THEN** the confirm button shows a spinner and is disabled, and after success the Modal closes, a success
  toast appears and the row is gone from the table
- **VERIFIED BY**: `apps/seller/src/features/listing/DeleteListingModal.test.tsx` `shows pending then closes with a success toast`

#### Scenario: Failed delete keeps the Modal open

- **WHEN** `deleteListingAction` returns `{ ok: false, error }`
- **THEN** the Modal stays open, shows the error in an `Alert` without a toast and the confirm button is enabled
  again
- **VERIFIED BY**: `apps/seller/src/features/listing/DeleteListingModal.test.tsx` `keeps the Modal open with an Alert and error toast on failure`

### Requirement: The listing studio is a validated, pending-aware form

`/seller/new` and `/seller/[id]/edit` SHALL render `ListingForm` as a Basic/Advanced Form of `Card` sections
(basic info, media, price and stock, variants, status) built from `FormItem` with `Input`, `Select` and `Radio`.
Required fields (title, price > 0, stock >= 0, category) SHALL show an inline `FormItem` error after blur or
submit and server-side `SellState` errors on the matching field. Submit SHALL set the primary `Button`
`isLoading` and disable all sections' controls until the action settles, and SHALL show a success toast (and a
`Result` link to the listing on create) or an error `Alert` without a toast. A saved edit is confirmed by the toast alone; an edit that ends pending review shows "Tin đăng đã được gửi và đang chờ kiểm duyệt." in an `Alert` by the save button instead, without a toast. The hidden `imageKeys` and `variants`
inputs and `saveListingAction` contract are unchanged. `/seller/[id]/edit` for a listing the principal does not
own SHALL show a 403 `Result`, whatever rights the caller holds; an unknown id SHALL show `not-found.tsx`.

#### Scenario: Required field error is announced

- **WHEN** the seller submits the form with an empty title
- **THEN** the title `FormItem` shows an error linked by `aria-describedby`, the Input has
  `aria-invalid="true"`, and no request is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `announces a missing title and sends no request`

#### Scenario: Submit is pending and non-repeatable

- **WHEN** the seller submits a valid form
- **THEN** the submit `Button` shows a spinner with unchanged width, is disabled so a second click does
  nothing, and on success a toast "Đã lưu" appears
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `is pending and non-repeatable, then toasts and shows the success Result`

#### Scenario: Create succeeds and the listing appears in the seller's list

- **WHEN** the seller creates a listing with valid data
- **THEN** a success state offers "Xem danh sách" and the new listing appears on `/seller`
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `is pending and non-repeatable, then toasts and shows the success Result`

#### Scenario: Server error is surfaced

- **WHEN** `saveListingAction` returns `{ ok: false, message }`
- **THEN** an `Alert` at the top of the form shows the message, no toast appears, the entered values are
  preserved and the submit button is enabled
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `surfaces a server error, keeps the values and re-enables submit`

#### Scenario: Editing someone else's listing is refused

- **WHEN** a seller or an admin opens `/seller/<id>/edit` of a listing owned by another seller
- **THEN** a 403 `Result` with a link back to `/seller` is shown and the form is not rendered
- **VERIFIED BY**: `apps/seller/src/app/seller/studio.test.tsx` `shows a 403 Result and no form for someone else's listing`, `apps/seller/src/app/seller/studio.test.tsx` `an admin may not edit the listing of somebody else`

### Requirement: Magic Listing is a controlled, non-destructive assist

The Magic Listing control SHALL call `magicListingAction` with the current title and category, show a pending
state (`Button isLoading`, `Spin` in the suggestion card) and render the result as a suggestion `Card` (title,
description, price range) with an "Áp dụng" `Button` per field and "Áp dụng tất cả". Applying SHALL set the
controlled form state; the component SHALL NOT read or write inputs through `document.getElementById` or
inject a default title. A non-empty field SHALL NOT be overwritten unless the seller applies it. On failure an
`Alert` with a retry `Button` SHALL show, without a toast, and the form stays editable.
A suggested price SHALL name the number of similar products it comes from. Without a suggested price the card SHALL say that
there are too few similar products and SHALL offer no price to apply.

#### Scenario: Suggestions are applied only on request

- **WHEN** the seller has typed a title and a description and runs Magic Listing
- **THEN** a suggestion card appears and the typed values are unchanged until the seller activates "Áp dụng"
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `applies suggestions only on request`

#### Scenario: Apply fills the controlled fields

- **WHEN** the seller activates "Áp dụng tất cả"
- **THEN** title, description and price fields show the suggestion values and submit sends them
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `submits the applied suggestion values`, `apps/seller/src/features/listing/ListingForm.test.tsx` `Áp dụng tất cả fills title, description and price`

#### Scenario: Magic Listing failure is recoverable

- **WHEN** `magicListingAction` returns `{ ok: false, error }`
- **THEN** an `Alert` with "Thử lại" is shown without a toast, and the seller can still submit manually
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `a failure shows an Alert with retry and leaves the form editable`

#### Scenario: A price names the similar products behind it

- **WHEN** a suggestion has a price range from 6 listings
- **THEN** the card shows the range with "Dựa trên 6 sản phẩm tương tự"
- **VERIFIED BY**: `apps/seller/src/features/listing/MagicListingAssist.test.tsx` `names the similar products behind the price`

#### Scenario: Without similar products the form shows no price

- **WHEN** a seller asks for a suggestion for a product that nobody else sells
- **THEN** the card says "Chưa đủ sản phẩm tương tự để gợi ý giá", has no price button, and "Áp dụng tất cả" leaves the price field as it is
- **VERIFIED BY**: `apps/seller/src/features/listing/MagicListingAssist.test.tsx` `says so when there are too few similar products`; `contexts/ai/ai/tests/unit/modules/ai_assistant/test_comparable_prices.py` `test_a_price_needs_five_comparable_listings`; `contexts/ai/ai/tests/unit/modules/ai_assistant/test_comparable_prices.py` `test_a_listing_that_shares_one_word_does_not_count`

### Requirement: The seller order detail is an Advanced Profile on real data

`/seller/orders/[id]` SHALL be a server component using real order data (`getOrder`), not hard-coded content.
It SHALL show `Breadcrumb`, a header `Descriptions` (order id, created at, payment method, tracking number), a
status `Statistic` with `Tag` (a shipped order with a delivery time reads "Đã giao"), a fulfilment `Stepper` of
five steps with `aria-current="step"` on the last reached one, `Tabs` for items (`Table`, line totals with
`PriceTag`) and shipment, and `Descriptions` for recipient, address and phone. The steps SHALL be Chờ xử lý, Đã
thanh toán, Đang giao hàng, Đã giao, Đã hoàn thành for an order paid online or with nothing to pay, and Chờ xử lý,
Đang giao hàng, Đã giao, Đã thanh toán, Đã hoàn thành for a cash order or one without a payment method. The
shipment tab SHALL read `LogisticsService.GetTracking` by order id, only when the tab is open and the order has a
tracking number, and SHALL show the parcel to the buyer with "Chuồn Chuồn", its code, its state and its steps.
A missing parcel of a shipped order that is not delivered SHALL read "Đang chờ tạo kiện", a missing parcel of any
other order "Chưa có thông tin vận chuyển", and a failed read "Chưa tải được hành trình". A cancelled order SHALL
be explained by the seller words of its cancel reason. "In phiếu" SHALL print only the packing slip: every element that is not the slip SHALL be
hidden in print, on the order page and on the print page, and so SHALL the returns tab inside it. The slip SHALL
hold no commission, net amount or wallet entry. "Giao cho Chuồn Chuồn", on the order page and in a row of the
order list, SHALL open a confirm `Modal` that names the order and has no field, and only its confirmation SHALL
call `shipOrderAction` (pending, disabled, toast with the tracking code, `revalidatePath`). A failure SHALL stay
in the dialog as an `Alert` without a toast, and a call without an answer is a failure with "Chưa nhận được kết
quả. Vui lòng thử lại.". The button SHALL be shown only for a paid order or a cash order that waits. An unknown
order or one not belonging to the seller SHALL show `not-found.tsx`.

#### Scenario: Detail shows the real order

- **WHEN** a seller opens `/seller/orders/<id>` for one of their orders
- **THEN** the recipient, items and totals shown match that order and no hard-coded sample buyer or product
  appears
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `shows the real order: recipient, items and totals`

#### Scenario: Shipping an order gives feedback

- **WHEN** the seller confirms "Giao cho Chuồn Chuồn" on a paid order
- **THEN** the confirm button is pending then disabled, a success toast appears, and the status `Tag` and
  `Stepper` show Shipped after revalidation
- **VERIFIED BY**: `apps/seller/src/features/seller/ShipOrderButton.test.tsx` `confirms, then closes with a toast`

#### Scenario: Shipping failure is reported

- **WHEN** `shipOrderAction` returns `{ ok: false, error }`
- **THEN** an `Alert` with the error stands in the dialog, no toast appears and the order status is unchanged
- **VERIFIED BY**: `apps/seller/src/features/seller/ShipOrderButton.test.tsx` `a failure keeps the Modal open with an Alert and no toast`, `contexts/ordering/order/internal/order/transitions_test.go` `TestUpdateOrderStatus_EveryPairForTheSeller`

#### Scenario: Unknown order is a not-found state

- **WHEN** a seller opens `/seller/orders/does-not-exist`
- **THEN** the seller `not-found.tsx` renders a `Result` with a link to `/seller/orders`
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `an unknown order is a not-found state`

#### Scenario: Print hides chrome

- **WHEN** the seller activates "In phiếu"
- **THEN** only the packing slip is printed, without the settlement card, the header actions or a toast
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerShell.test.tsx` `hides the sidebar and the mobile top bar when printing`, `apps/seller/src/app/seller/orders/[id]/page.test.tsx` `prints the packing slip and nothing outside it`, `e2e/tests/e2e/features/seller/seller_cockpit.feature` `Order detail shows the real order and shipping gives feedback`

#### Scenario: The hand-over asks for no code

- **WHEN** the seller hands an order over, from a row or from the order page
- **THEN** no field asks for a code and the toast names the code that was made
- **VERIFIED BY**: `apps/seller/src/features/seller/ShipOrderButton.test.tsx` `asks for no code and shows the one that was made`

#### Scenario: The parcel tab is loaded, awaited or unavailable

- **WHEN** the shipment tab is opened for a shipped order with a parcel, without one, and while `logistics` is down
- **THEN** it shows the parcel and its steps, then "Đang chờ tạo kiện", then "Chưa tải được hành trình" beside the order
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `the parcel tab: loaded, awaited, unavailable`

#### Scenario: The parcel is read only in its tab

- **WHEN** the order page is opened on the items or returns tab, or for an order without a tracking number
- **THEN** `GetTracking` is not called
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/[id]/page.test.tsx` `reads the parcel only in its tab`

#### Scenario: A cash order on the road is not paid

- **WHEN** a seller opens a shipped cash order that is not delivered
- **THEN** "Đang giao hàng" is the current step and "Đã thanh toán" is not reached
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/fulfilment.test.ts` `a cash order on the road is not paid`

#### Scenario: A delivered order reads Đã giao

- **WHEN** a shipped order has a delivery time
- **THEN** its status reads "Đã giao" and it is not yet "Đã hoàn thành"
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerOrdersTable.test.tsx` `a delivered order reads Đã giao`

#### Scenario: A lost parcel does not say that stock went back

- **WHEN** a seller opens an order that was cancelled because its parcel was lost
- **THEN** the page says that the stock was not added back
- **VERIFIED BY**: `apps/seller/src/features/seller/OrderDetailView.test.tsx` `a lost parcel does not say that stock went back`

#### Scenario: The returns are not printed

- **WHEN** the seller prints from the returns tab
- **THEN** no return and no wallet amount of it is printed
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/[id]/page.test.tsx` `prints no return with what the wallet paid`

#### Scenario: The list asks before it hands over

- **WHEN** the seller presses "Giao cho Chuồn Chuồn" in a row
- **THEN** a dialog names the order and nothing is sent until it is confirmed
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/seller_cockpit.feature` `The order list asks before it hands an order over`, `apps/seller/src/features/seller/SellerOrdersTable.test.tsx` `offers the hand-over only for an order to ship, and asks first`

#### Scenario: Only an order to ship offers the hand-over

- **WHEN** an online order waits for its payment, and another order is paid or cash on delivery
- **THEN** only the paid and the cash order offer the hand-over, in the list and on the page
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerOrdersTable.test.tsx` `offers the hand-over only for an order to ship, and asks first`, `apps/seller/src/app/seller/orders/[id]/page.test.tsx` `offers no hand-over for an order that waits for its payment`, `apps/seller/src/app/seller/orders/[id]/page.test.tsx` `offers the hand-over for a cash order`

#### Scenario: A hand-over without an answer

- **WHEN** the hand-over call throws, or its gateway call brings no answer
- **THEN** the dialog stays open and says that no result came
- **VERIFIED BY**: `apps/seller/src/features/seller/ShipOrderButton.test.tsx` `a call that throws is a failure in the Modal`, `apps/seller/src/features/order/actions.test.ts` `says that no result came: %s`

### Requirement: Analysis page shows KPIs, funnel and revenue with a URL range

`/seller/analytics` SHALL render (Dashboard › Analysis) a `Statistic` row (revenue, orders, impressions,
conversion), a funnel `Card` with `Progress` rows for impressions, views, adds and orders from
`getSellerFunnel`, and a revenue-by-day `Table` from `getRevenueBreakdown`, with range `Tabs` (`7d`, `30d`,
`90d`) in `?range=`. It SHALL NOT render mock data (`SellerAnalyticsMock` is removed). A gateway error SHALL
show an `Alert` with a retry link, and an empty series an `Empty`.

#### Scenario: Range tab changes the data via the URL

- **WHEN** the seller selects "30 ngày"
- **THEN** the URL contains `range=30d` and the revenue table and totals cover the last 30 days

#### Scenario: Metrics summary is visible

- **WHEN** the seller opens `/seller/analytics`
- **THEN** the dashboard and the revenue metrics summary (`Statistic` row) are visible

#### Scenario: Analytics failure is recoverable

- **WHEN** `getSellerFunnel` throws
- **THEN** an `Alert` with a "Thử lại" link to the same URL is shown and the rest of the page still renders
- **VERIFIED BY**: `apps/seller/src/app/seller/analytics/analytics.test.tsx` `a funnel failure shows an Alert with a retry link and the rest still renders`

### Requirement: Wallet, plans, ads and bundles use Server Actions with the shared mutation contract

`/seller/wallet`, `/seller/plans`, `/seller/ads` and `/seller/bundles` SHALL be server pages composed of
`Statistic`, `Card`, `Table`, `Pagination` and `FormItem`-based forms. Payout, subscribe, cancel-subscription,
create-ad-campaign and create-bundle SHALL be Server Actions returning `{ ok: boolean; error?: string; data?: T }`
that call `revalidatePath` for their route; their client buttons SHALL show a pending state, be disabled while
pending and when the action is not applicable (zero balance, current plan, fewer than 2 bundle items), and show a
success toast. A refused ad campaign or combo SHALL be shown in an `Alert` without a toast; payout, subscribe and cancel-subscription SHALL show an error toast. Payout SHALL require a confirm `Modal` that asks for the bank, the account number and the account name and calls
`RequestPayout`; subscribe and cancel-subscription SHALL require a
confirm `Modal` that states the charge or the period end. Plans SHALL mark the current plan with a `Tag`.

#### Scenario: Payout confirms, pends and toasts

- **WHEN** a seller with a positive balance activates "Rút tiền", enters the bank details and confirms
- **THEN** the confirm button is pending then disabled, a success toast appears and the balance and ledger
  refresh
- **VERIFIED BY**: `apps/seller/src/features/seller/PayoutButton.test.tsx` `asks for confirmation first, then pends and toasts`; `contexts/payment/payment/internal/store/payout_tx_test.go` `TestRequestPayoutTxConcurrentSameKeyDebitsOnce`; `apps/seller/src/features/seller/actions.test.ts` `returns ok and revalidates the wallet`

#### Scenario: Payout is disabled without balance

- **WHEN** the balance is 0
- **THEN** the payout `Button` is disabled with `aria-disabled="true"` and explains why
- **VERIFIED BY**: `apps/seller/src/features/seller/PayoutButton.test.tsx` `is disabled with an explanation when the balance is 0`, `apps/seller/src/app/seller/accounts.test.tsx` `disables payout at zero balance`

#### Scenario: Current plan cannot be re-subscribed

- **WHEN** the seller views `/seller/plans`
- **THEN** the current plan shows a "Gói hiện tại" `Tag` and a disabled button, other plans show an enabled
  "Nâng cấp" button above the current tier and an enabled "Hạ gói" button below it
- **VERIFIED BY**: `apps/seller/src/features/seller/SubscribeButton.test.tsx` `current plan cannot be re-subscribed: disabled Gói hiện tại button`, `apps/seller/src/app/seller/plans/page.test.tsx` `treats a missing subscription as FREE`

#### Scenario: Action errors use the error field

- **WHEN** `createBundleAction` returns `{ ok: false, error: "Chọn ít nhất 2 sản phẩm cho combo." }`
- **THEN** the field or an `Alert` shows that message and no toast appears
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerForms.test.tsx` `shows the server error in an Alert`, `apps/seller/src/features/seller/SellerForms.test.tsx` `shows the field error, and sends nothing when fewer than 2 are picked`

#### Scenario: Bundle creation succeeds

- **WHEN** the seller creates a valid bundle
- **THEN** a success toast appears, the form resets and the bundle appears in the list after revalidation
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerForms.test.tsx` `creates a bundle: pending, success toast, form reset`

### Requirement: The seller can set the shop display name

The seller area SHALL provide a shop profile form (a `/seller/shop` page linked from the sidebar, Ant Pro
Basic Form) with a `FormItem` for the shop display name, saved through a Server Action that calls
`ShopService.UpdateShop` with the name and the version that was read. The field SHALL be trimmed, required to be 1–80 characters, show inline validation, a
pending submit, and a success or error toast, and SHALL be pre-filled with the current name.

#### Scenario: Saving a new shop name is reflected on the storefront

- **WHEN** a seller enters "Nhà Sách An Nhiên" and submits the shop profile form
- **THEN** the submit button shows pending, a success toast appears, and the shop page and the PDP
  shop header show "Nhà Sách An Nhiên"
- **VERIFIED BY**: `apps/seller/src/features/seller/ShopProfileForm.test.tsx` `saves a new name: pending, then a success toast`, `e2e/tests/e2e/features/shop/shop_everywhere.feature` `Shop name: The same everywhere`

#### Scenario: An empty or too long name is rejected inline

- **WHEN** a seller submits a blank name or one longer than 80 characters
- **THEN** no request is sent and the field shows an inline error linked by `aria-describedby`
- **VERIFIED BY**: `apps/seller/src/features/seller/ShopProfileForm.test.tsx` `rejects a blank name inline and sends nothing`

### Requirement: Every seller route defines loading, empty, error and not-found states

Each seller route segment SHALL provide a `loading.tsx` whose `Skeleton` has the same footprint as the final
layout (KPI row, filter bar, table rows, form sections), an `error.tsx` rendering a `Result` with a retry
`Button` (`reset`) and a link to `/seller`, and a `not-found.tsx` (segment level) rendering a `Result` with a
link to `/seller`. Tables SHALL show `Empty` with a primary recovery action when there is no data and an
`Alert` with retry when a gateway read fails.

#### Scenario: Skeleton matches the page footprint

- **WHEN** `/seller` is requested while its data is pending
- **THEN** a skeleton with the KPI row and table rows is shown, and when data arrives the page content
  height does not shift (CLS = 0)

#### Scenario: Route error offers recovery

- **WHEN** a seller page throws during render
- **THEN** `error.tsx` shows a `Result` with "Thử lại" calling `reset` and a link to `/seller`

#### Scenario: Empty product list shows a call to action

- **WHEN** a seller has no listings
- **THEN** the product table area shows `Empty` ("Shop chưa có sản phẩm") with a primary "Thêm sản phẩm" link
- **VERIFIED BY**: `apps/seller/src/app/seller/products/page.test.tsx` `shows the empty product state with a call to action`

#### Scenario: List read failure shows an Alert

- **WHEN** `listMyListings` throws
- **THEN** an `Alert` with a retry link is shown above an empty table instead of a raw error string
- **VERIFIED BY**: `apps/seller/src/app/seller/products/page.test.tsx` `an Alert with retry replaces the table when the list read fails`

### Requirement: Seller pages follow the zero-layout-shift rules

Product and listing images SHALL use `Image` with a fixed aspect (`aspect-square`, 1:1) and a fallback;
images below the first screen (table thumbnails past the first rows, media grid) SHALL be lazy loaded; async
blocks SHALL render a `Skeleton` fallback via `loading.tsx` or `Suspense`; `Statistic` with `loading` SHALL
keep its height; the shell SHALL NOT change content width after hydration on mobile.

#### Scenario: Thumbnails reserve their space

- **WHEN** the product table renders listings with slow-loading images
- **THEN** each thumbnail box is already 1:1 and the row height does not change when the image loads
- **VERIFIED BY**: `apps/seller/src/app/seller/products/page.test.tsx` `keeps thumbnails 1:1 and lazy after the first screen`

#### Scenario: Below-the-fold images are lazy

- **WHEN** a seller has 20 listings on the page
- **THEN** thumbnails after the first screen have `loading="lazy"`

### Requirement: Type scale and brand colour follow the design system

Seller pages SHALL use only the 12/14/16/20/24px type scale (no text below 12px) and Tier 2 colour aliases
(no raw hex or arbitrary `-[..]` values). Brand colour SHALL appear only on the single primary CTA of a page,
on prices (`PriceTag`) and on badges; success and danger states SHALL use the `success` / `danger` aliases.

#### Scenario: Token lint passes on seller code

- **WHEN** `npm run check` runs after the change
- **THEN** the token lint reports no raw hex, `rgb()` or arbitrary `-[..]` value in `seller`
  `src/app/seller/**`, `src/app/sell/**` or `src/features/seller/**`
- **VERIFIED BY**: `apps/seller/src/lib/check-tokens.test.ts` `has no token lint violation`

#### Scenario: One primary CTA per page

- **WHEN** `/seller/orders` is rendered
- **THEN** at most one brand-filled primary `Button` is visible in the page header and other actions are
  `outline` or `ghost`
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `has no brand-filled primary button`

### Requirement: Layouts are responsive at 375px and desktop

At 375px the seller pages SHALL have no horizontal page scroll: KPI `Statistic` cells in a two-column grid,
table rows shown as stacked blocks below 768px, the filter bar stacked, form actions in a sticky bottom bar, and
`Pagination` links that fit the width. At >= 1024px the layout SHALL show the sidebar, a four-up KPI row and full
tables.

#### Scenario: No page-level horizontal scroll at 375px

- **WHEN** `/seller`, `/seller/orders` and `/seller/orders/<id>` are opened at a 375px viewport
- **THEN** `document.documentElement.scrollWidth` equals the viewport width

#### Scenario: Form actions stay reachable on mobile

- **WHEN** the listing studio is scrolled to the middle at 375px
- **THEN** the Save button remains visible in the sticky bottom bar

#### Scenario: Desktop shows a four-up KPI row

- **WHEN** `/seller` is opened at 1280px
- **THEN** the four KPI `Statistic` cells appear in one row next to the sidebar
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `puts the four KPI cells in one row on desktop`

### Requirement: Tracking hooks and public links stay unchanged

The seller routes SHALL NOT add, remove or alter `TrackLink`, `TrackImpression`, `SearchImpressions`,
`AnalyticsProvider`, recommendation placement attribution or any `data-*` attribute used by tracking. Product
links to `/listing/[id]` and the public shop link SHALL remain plain links to the same URLs, and the analytics
data read by the Analysis page SHALL still come from `getSellerFunnel` and `getRevenueBreakdown`.

#### Scenario: Impression, click and attribution events still fire

- **WHEN** a buyer session views a listing, clicks it from search and adds it to cart after this change
- **THEN** the tracking events (impression, click with placement attribution) are still emitted with the same
  payload shape, and the seller funnel on `/seller/analytics` counts them

#### Scenario: Row links keep their targets

- **WHEN** the seller activates the title link of a product row
- **THEN** the browser opens `/listing/<id>` exactly as before

### Requirement: `/sell` keeps redirecting to the listing studio

`/sell` SHALL remain a redirect to `/seller/new` (server `redirect`, no client code).

#### Scenario: /sell redirects

- **WHEN** a seller opens `/sell`
- **THEN** the browser lands on `/seller/new`
- **VERIFIED BY**: `apps/seller/src/app/sell/page.test.ts` `sell redirects to seller new`

### Requirement: The seller ads page lists campaigns from the service

`/seller/ads` SHALL list the signed-in seller's ad campaigns from `SponsoredService.ListMyAdCampaigns`, 20 per page
with the page in the URL, each row showing the listing title, bid, budget, spent, remaining budget, impressions,
paid clicks, free clicks and a status label, all money as integer VND. The list SHALL survive a reload and SHALL include a campaign
immediately after it is created. A failed list call SHALL affect only the list.

#### Scenario: Campaigns persist after reload

- **WHEN** a seller who created a campaign with budget 50 000 and bid 1 000 reloads `/seller/ads`
- **THEN** the table shows one row with "1.000đ" bid, "50.000đ" budget, "0đ" spent, "50.000đ" remaining, 0 impressions, 0 paid clicks, 0 free clicks and "Đang chạy"
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/sponsored_campaign_mgmt_test.go` `TestListMyAdCampaignsReturnsOwnNewestFirstWithCounters`; `apps/seller/src/lib/gateway/promotion.contract.test.ts` `listMyAdCampaigns reads a generated ListMyAdCampaignsResponse`; `apps/seller/src/features/seller/AdCampaignTable.columns.test.tsx` `shows every money column and counter`

#### Scenario: Spend and counters come from the service

- **WHEN** a buyer's click has charged the campaign once at bid 1 000 and the seller opens `/seller/ads`
- **THEN** the row shows "1.000đ" spent, "49.000đ" remaining, 1 paid click and at least 1 impression
- **VERIFIED BY**: `contexts/growth/promotion/internal/sponsored/sponsored_click_test.go` `TestRecordClickChargesBidOnce`; `contexts/growth/promotion/internal/rpc/sponsored_campaign_mgmt_test.go` `TestListMyAdCampaignsReturnsOwnNewestFirstWithCounters`; `apps/seller/src/lib/gateway/promotion.contract.test.ts` `listMyAdCampaigns reads a generated ListMyAdCampaignsResponse`; `apps/seller/src/features/seller/AdCampaignTable.columns.test.tsx` `shows every money column and counter`

#### Scenario: Seller with no campaign sees an empty state

- **WHEN** a seller with no campaigns opens `/seller/ads`
- **THEN** the table shows "Chưa có chiến dịch nào" and the create form is still rendered
- **VERIFIED BY**: `apps/seller/src/features/seller/AdCampaignTable.test.tsx` `renders empty state`

#### Scenario: Campaigns are paged at 20

- **WHEN** a seller has 21 campaigns and opens `/seller/ads` and then `/seller/ads?page=2`
- **THEN** the first page shows 20 rows and the second shows 1 row
- **VERIFIED BY**: `apps/seller/src/app/seller/ads/page.test.tsx` `pages campaigns at 20`

#### Scenario: List failure degrades only the list

- **WHEN** `ListMyAdCampaigns` fails with UNAVAILABLE or exceeds the 2 s timeout
- **THEN** the list shows an error alert "Không tải được chiến dịch" with a "Thử lại" link, the create form renders, and the page responds 200
- **VERIFIED BY**: `apps/seller/src/app/seller/ads/page.test.tsx` `list error degrades only the list`

#### Scenario: Guest and non-seller are not authorized to open the page

- **WHEN** an unauthenticated guest (401) opens `/seller/ads`, and separately a signed-in buyer without `listing.write` opens it
- **THEN** the guest is redirected to the login page with `/seller/ads` as the return path, the buyer sees no campaign data, and no `ListMyAdCampaigns` call is made for either
- **VERIFIED BY**: `apps/seller/src/app/seller/ads/page.test.tsx` `non-seller without listing.write sees no data and no list call is made`, `apps/seller/src/app/seller/layout.test.tsx` `uses x-pathname header`

### Requirement: A seller can pause and resume a campaign

Each campaign row SHALL offer "Tạm dừng" when the status is ACTIVE and "Tiếp tục" when it is PAUSED, calling
`PauseAdCampaign` or `ResumeAdCampaign` through a Server Action that returns `{ ok, error?, data? }`, shows a
pending state, is disabled while pending, toasts a success, shows a refusal in an `Alert` and refreshes the row from the service response. A
campaign in `PAUSED_BUDGET` SHALL show "Hết ngân sách" with the resume button disabled, and an ENDED campaign
SHALL show no action. A campaign of another seller SHALL NOT be actionable: the service returns NOT_FOUND and the
UI reports "Không tìm thấy chiến dịch.".

#### Scenario: Pause an active campaign

- **WHEN** the seller activates "Tạm dừng" on an ACTIVE campaign
- **THEN** the row status becomes "Tạm dừng" and the button becomes "Tiếp tục", still so after reload, and the campaign is no longer served to buyers
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/seller_ads_ui.feature` `Pause an active campaign`

#### Scenario: Resume a paused campaign

- **WHEN** the seller activates "Tiếp tục" on a PAUSED campaign whose remaining budget is at least its bid
- **THEN** the row status becomes "Đang chạy" and the button becomes "Tạm dừng", still so after reload
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/seller_ads_ui.feature` `Pause an active campaign`

#### Scenario: Budget-exhausted campaign cannot resume

- **WHEN** a campaign has spent so that remaining budget (400đ) is below its bid (500đ or more) and the seller opens `/seller/ads`
- **THEN** the row shows "Hết ngân sách" and the resume button is disabled, and if the action is still forced an `Alert` reads "Ngân sách còn lại thấp hơn giá thầu, không thể tiếp tục chạy." and the status is unchanged
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `resume maps FAILED_PRECONDITION to the budget message`

#### Scenario: Ended campaign has no action

- **WHEN** a campaign has status ENDED
- **THEN** its row shows "Đã kết thúc" and neither "Tạm dừng" nor "Tiếp tục" is rendered
- **VERIFIED BY**: `apps/seller/src/features/seller/AdCampaignTable.test.tsx` `ended row has no action`

#### Scenario: Double click issues one call

- **WHEN** the seller double-clicks "Tạm dừng"
- **THEN** the button is disabled after the first click and exactly one `PauseAdCampaign` call is made
- **VERIFIED BY**: `apps/seller/src/features/seller/AdCampaignTable.test.tsx` `double click pauses once`

#### Scenario: Another seller's campaign is not found

- **WHEN** seller B submits Pause or Resume with the id of seller A's campaign
- **THEN** the action returns `ok: false` with "Không tìm thấy chiến dịch.", A's campaign is unchanged, and B's list does not contain it
- **VERIFIED BY**: `contexts/growth/promotion/internal/rpc/sponsored_campaign_mgmt_test.go` `TestPauseAdCampaignOtherSellerNotFound`, `contexts/growth/promotion/internal/rpc/sponsored_campaign_mgmt_test.go` `TestResumeAdCampaignOtherSellerNotFound`

### Requirement: The campaign form enforces the minimum bid

The create form SHALL reject a per-click bid below the lowest bid, or above the highest bid or budget, that `ListMyAdCampaigns`
names, and a budget below the bid, with a field error and without a call; a bid of exactly the lowest bid SHALL be accepted. No
bid limit SHALL be typed in the app. `createAdCampaignAction` SHALL leave the limits to `promotion` and show its refusal.

#### Scenario: Bid below minimum is rejected

- **WHEN** promotion names a lowest bid of 500 and the seller submits a campaign with bid 499
- **THEN** the field error names the lowest bid and no `CreateAdCampaign` call is made
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerForms.test.tsx` `rejects bid below 500`, `apps/seller/src/features/seller/sellerFormRules.test.tsx` `takes the lowest bid from promotion`, `apps/seller/src/features/seller/actions.test.ts` `leaves the lowest bid to promotion (Bid below minimum is rejected)`

#### Scenario: Bid of exactly 500 is accepted

- **WHEN** the seller submits a campaign with bid 500 and budget 5 000
- **THEN** the campaign is created and appears in the list as "Đang chạy" with "500đ" bid
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerForms.test.tsx` `accepts bid of exactly 500 and keeps no client-only list (Bid of exactly 500 is accepted)`

#### Scenario: Ad form: budget below the bid is rejected

- **WHEN** the seller submits bid 1 000 and budget 800
- **THEN** the field error "Ngân sách phải lớn hơn hoặc bằng giá thầu." is shown and no call is made
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerForms.test.tsx` `rejects budget below bid`

### Requirement: The seller order page shows the settlement breakdown

`/seller/orders/[id]` SHALL show a card "Đối soát thanh toán" with the statement of the order, using only the values of
`PaymentService.GetOrderStatement`: one row for each total with its Vietnamese label and its sign, the commission with its rate, as "0đ" when a sale had none,
the net "Thực nhận qua ví", the part that the buyer paid with xu when it is not 0, whether the money of the order is still
held while the net is above 0, and then each line, oldest first. For a cash order the card SHALL say how much cash the
seller received, and how much of it is known to be given back, and that it did not go through the wallet. Amounts SHALL be formatted as
integer VND, and the app SHALL NOT add them up. The page SHALL request the statement only after the existing ownership check passes. For an
order that `payment` has nothing about, the card SHALL say that it has not settled. A failed call SHALL say that the statement could not be loaded, SHALL show no amount, and SHALL
affect only the card.

#### Scenario: Breakdown of a settled order

- **WHEN** the owning seller opens `/seller/orders/[id]` of an order paid online with items_subtotal 300 000,
  shipping 30 000 and shop voucher 20 000 (credited 310 000, commission 14 000 at 500 bps) that was released on 5/1/2027
- **THEN** the card shows "Thanh toán đơn hàng" "310.000đ", "Phí hoa hồng (5%)" "-14.000đ", "Thực nhận qua ví" "296.000đ" and
  "Tiền của đơn này không còn bị giữ từ 5/1/2027.", and the table "Bút toán của đơn" has the two lines
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/order_statement_test.go` `TestTheSellerReadsTheStatement`; `edge/gateway/internal/edge/seller_money_test.go` `TestTheStatementReachesPaymentWithTheCaller`; `apps/seller/src/lib/gateway/payment.test.ts` `maps the statement of an order with a limit of 2 s`; `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `shows the totals, the net and the lines of an order`; `apps/seller/src/lib/gateway/payment.contract.test.ts` `getOrderStatement reads a generated GetOrderStatementResponse`

#### Scenario: Breakdown after a partial refund

- **WHEN** the owning seller opens the order page after a 40% partial return refund has been booked
  (commission returned 5 600, refund 124 000)
- **THEN** the card shows "Hoàn phí hoa hồng" "5.600đ", "Hoàn tiền cho người mua" "-124.000đ" and the net "177.600đ", equal to
  the `net` of the answer
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_test.go` `TestTheStatementOfTheWorkedOrder`; `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `shows what a partial refund took and gave back`

#### Scenario: Zero commission is shown, not hidden

- **WHEN** the answer has the credit of a sale, no COMMISSION among its totals and commission_rate_bps 0
- **THEN** the card shows "Phí hoa hồng (0%)" with "0đ" and a net equal to the credit
- **VERIFIED BY**: `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `shows a sale without a commission with 0% and a zero amount`

#### Scenario: Seller wallet: A cash order says what the seller has in hand

- **WHEN** the seller opens a completed cash order of 500 000 without xu and voucher, and one of which 100 000 was given back in cash
- **THEN** the first card says "Bạn đã nhận 500.000đ tiền mặt của đơn này. Khoản này không đi qua ví." and "Đơn này không có bút toán nào qua ví.", without a net, the second also says "Bạn đã trả lại người mua 100.000đ tiền mặt.", and neither says "Đơn chưa được đối soát vào ví"
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_pg_test.go` `TestTheCashOfAnOrderStandsBesideItsLines`; `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `says what the seller of a cash order has in hand`

#### Scenario: Seller wallet: A cash order with xu has both

- **WHEN** the seller opens a completed cash order for which Agora credited a part that the buyer paid with xu
- **THEN** the card has the sentence about the cash, the row "Agora trả phần xu và mã giảm giá sàn", the net of the wallet alone, and the part paid with xu
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_test.go` `TestACashOrderWithXuAndVoucherHasLinesAndCash`; `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `keeps the cash out of the net of the wallet`

#### Scenario: Seller wallet: The card says whether the money is held

- **WHEN** the seller opens an order with a net above 0 that is not released, one that is, and one that was refunded as a whole
- **THEN** the first says "Tiền của đơn này trong ví còn đang bị giữ.", the second that it is no longer held and since which day, and the third neither
- **VERIFIED BY**: `contexts/payment/payment/internal/store/order_statement_pg_test.go` `TestTheStatementSaysWhenTheOrderWasReleased`; `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `says whether the money of the order is held`

#### Scenario: Seller wallet: An order that was booked for the wrong seller shows its correction

- **WHEN** the sale of an order was booked for another seller, and the owning seller opens the order after Agora credited him 296 000 by a correction
- **THEN** the card has the one row "Agora sửa bút toán" "296.000đ" and the same net, no row for a commission, and nothing about the other seller
- **VERIFIED BY**: `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `shows an order that has only a correction`

#### Scenario: Unsettled order shows the not-settled state

- **WHEN** the owning seller opens the page of an order that is paid and not credited yet, whose `GetOrderStatement` returns NOT_FOUND
- **THEN** the card shows "Đơn chưa được đối soát vào ví" and no amount rows, and the rest of the order page renders
- **VERIFIED BY**: `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `says that an order has not settled and shows no amount`

#### Scenario: Settlement service failure degrades only the card

- **WHEN** `GetOrderStatement` fails with UNAVAILABLE or exceeds the 2 s timeout while the order itself loads
- **THEN** the card shows an error alert "Chưa tải được đối soát thanh toán" with a "Thử lại" link and no amount, the order items,
  totals and tabs still render, and the page responds 200
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/[id]/page.test.tsx` `a failed statement degrades only the card`; `apps/seller/src/lib/gateway/payment.test.ts` `a statement that fails or takes too long is unavailable`

#### Scenario: Another seller's order is not found and nothing is fetched

- **WHEN** a seller opens `/seller/orders/[id]` of an order that belongs to a different seller
- **THEN** the response is the not-found page and no `GetOrderStatement` call is made
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/[id]/page.test.tsx` `another seller's order is not found and nothing is fetched`, `contexts/payment/payment/internal/rpc/order_statement_test.go` `TestWhoReadsAStatement`

#### Scenario: Guest cannot see the breakdown

- **WHEN** a visitor without a session requests `/seller/orders/[id]`
- **THEN** the visitor is redirected to login and the response contains no settlement amounts
- **VERIFIED BY**: `apps/seller/src/app/seller/layout.test.tsx` `[Param-less layout uses the x-pathname header] uses x-pathname header`

#### Scenario: Large amounts keep integer precision

- **WHEN** the response holds a credit of 9 007 199 254 740 000 (below 2^53) and a commission of -450 359 962 737 000
- **THEN** the card renders both exactly as formatted integer VND with no fractional digit
- **VERIFIED BY**: `apps/seller/src/lib/gateway/payment.test.ts` `maps int64 amounts of a statement without rounding`

#### Scenario: Balanced ledger: The rows add up to the net

- **WHEN** the seller opens an order with a platform voucher after a goodwill refund that Agora bears
- **THEN** the card has the rows "Thu hồi hỗ trợ mã giảm giá sàn" and "Agora bù khoản hoàn", and all rows add up to the net
- **VERIFIED BY**: `apps/seller/src/features/seller/OrderStatementCard.test.tsx` `adds up to the net with a voucher part and a compensation`

### Requirement: The wallet ledger shows Vietnamese type labels

The `/seller/wallet` ledger Table SHALL show every line of the wallet, newest first, 20 to a page, with the cursor of
`ListLedgerEntries`, and SHALL NOT end before the last line. A line about an order SHALL link to that order; a line without one SHALL have no link. The Table SHALL show a Vietnamese label for each wallet transaction type: ORDER_SETTLEMENT
"Thanh toán đơn hàng", PAYOUT "Rút tiền", REFUND_DEDUCTION "Hoàn tiền cho người mua", COMMISSION "Phí hoa hồng",
COMMISSION_REVERSAL "Hoàn phí hoa hồng", SUBSCRIPTION_FEE "Phí gói người bán", AD_SPEND "Chi phí quảng cáo",
PLATFORM_VOUCHER_CLAWBACK "Thu hồi hỗ trợ mã giảm giá sàn", COMPENSATION "Agora bù khoản hoàn", ADJUSTMENT "Agora sửa bút toán", DEBT_REPAID "Chuyển khoản để trả nợ", DEBT_WRITTEN_OFF "Agora xóa nợ". The status SHALL read "Đang xử lý", "Hoàn tất", "Bị từ chối" or "Không thành công". A type or
status that this build does not know SHALL be shown as "Không xác định".

#### Scenario: Commission rows are labelled

- **WHEN** the seller opens `/seller/wallet` after an order settled with commission 14 000
- **THEN** the ledger shows a row "Thanh toán đơn hàng" and a row "Phí hoa hồng" with amount "-14.000đ", and the text
  "COMMISSION" appears in no cell
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `ledger rows show Vietnamese types and statuses`

#### Scenario: Seller wallet: The ledger goes on after its first page

- **WHEN** a seller with 45 lines opens the wallet on the second page of the payout history and presses "Trang sau" of the ledger twice
- **THEN** the pages have 20, 20 and 5 lines, each page asks with the cursor of the one before, the last has no "Trang sau", "Trang đầu" leads to the first, and the payout history stays on its second page
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `the ledger goes on with the cursor of the server`

#### Scenario: Seller wallet: A line leads to its order

- **WHEN** the ledger has a refund of an order, a correction of an order, a payout and a repayment
- **THEN** the first two link to `/seller/orders/<order>` and name the order, and the other two have no link
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `a line links to its order`; `contexts/payment/payment/internal/rpc/wallet_ledger_test.go` `TestALineNamesItsBatchAndItsOrder`

#### Scenario: Every known type has a label

- **WHEN** the label function receives each named value of `WalletTransactionType` and of `WalletEntryStatus`
- **THEN** it returns a Vietnamese label of its own for each
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/ledgerLabels.test.ts` `has its own Vietnamese label for every value of the contract`

#### Scenario: Unknown or empty type falls back

- **WHEN** a ledger entry has a type or status that this build does not know, or none
- **THEN** the cell shows "Không xác định" and the page does not error
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/ledgerLabels.test.ts` `shows a value that this build does not know as unknown`

#### Scenario: Ledger load failure keeps the existing error state

- **WHEN** `ListLedgerEntries` fails while the wallet page loads, or refuses the cursor in the address
- **THEN** the page shows "Không tải được lịch sử giao dịch" with "Thử lại", which leads to the first page, says nowhere that there are no lines, and no label is rendered from stale data
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `ledger error keeps the retry state`

#### Scenario: Guest cannot see the ledger

- **WHEN** a visitor without a session requests `/seller/wallet`
- **THEN** the visitor is redirected to login and the response contains no ledger rows
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `guest is redirected to login`

### Requirement: One payout submission never becomes two payouts

The payout dialog SHALL send one idempotency key per submission and SHALL reuse it when the same submission is sent again. A definite refusal SHALL leave the fields editable as long as every attempt of the submission had an answer. Once an attempt has no definite answer (`UNAVAILABLE`, a timeout, a rate limit, an internal error or a lost connection), the dialog SHALL lock the amount, the bank details and the key until the submission succeeds, also after it is closed and opened again, and SHALL offer only to send the same submission again, because a replay returns the first payout with its first bank details. A definite refusal of such a retry SHALL show its reason and SHALL NOT unlock the dialog, because it says nothing about the first attempt. Loading the page again starts a new submission, with the payout history on the same page. The next submission after a success SHALL use a new key.

#### Scenario: Seller payout: The dialog sends the bank details to RequestPayout
- **WHEN** a seller enters 500000, the bank "VCB", an account number and an account name, and confirms
- **THEN** the action sends the amount, the three bank fields and one key of 1 to 64 characters of `[A-Za-z0-9._:-]` to `RequestPayout`
- **VERIFIED BY**: `apps/seller/src/features/seller/PayoutButton.test.tsx` `asks for confirmation first, then pends and toasts`, `apps/seller/src/lib/gateway/payment.test.ts` `sends the bank details and the idempotency key`

#### Scenario: Seller payout: Missing or malformed bank details are rejected in the form
- **WHEN** the bank or the account name is empty, or the account number is not 6 to 19 digits
- **THEN** the confirm button is disabled, and the action called with such input returns an error without a gateway call
- **VERIFIED BY**: `apps/seller/src/features/seller/PayoutButton.test.tsx` `cannot be confirmed without valid bank details`, `apps/seller/src/features/seller/actions.test.ts` `rejects invalid bank details without calling the gateway`

#### Scenario: Seller payout: An attempt without an answer locks the fields
- **WHEN** the call fails with `UNAVAILABLE`, and the seller closes the dialog, opens it again and confirms
- **THEN** the amount and the bank fields are disabled with their first values, and the second call carries the same key and values
- **VERIFIED BY**: `apps/seller/src/features/seller/PayoutButton.test.tsx` `locks the fields while an attempt has no answer and resends the same submission`

#### Scenario: Seller payout: A refused retry of an unanswered attempt stays locked
- **WHEN** an attempt has no answer, its retry is definitely refused, and the seller closes the dialog, opens it again and confirms
- **THEN** the dialog shows the reason of the refusal, the fields stay disabled with their first values, and every call carries the same key and values
- **VERIFIED BY**: `apps/seller/src/features/seller/PayoutButton.test.tsx` `keeps the submission locked when the retry of an unanswered attempt is refused`

#### Scenario: Seller payout: A refused attempt can be corrected
- **WHEN** the first call of a submission is refused with `FAILED_PRECONDITION`
- **THEN** the dialog shows the reason and the fields stay editable
- **VERIFIED BY**: `apps/seller/src/features/seller/PayoutButton.test.tsx` `keeps the fields editable after a refusal`

### Requirement: The wallet shows the payout history

`/seller/wallet` SHALL list the seller's payouts from `ListPayoutHistory`, newest first, with the amount, the bank, the request date and the status in Vietnamese ("Đang chờ", "Đang xử lý", "Đã chuyển tiền", "Không thành công", "Bị từ chối"). A rejected and a failed payout SHALL show the reason in the words of its code. A payout that was transferred SHALL show the day of the transfer and the transfer code, also when the bank returned the money later; no other payout, an approved one with a code included, SHALL show them or say that money was transferred. The page SHALL NOT show the account number. A failure to load the history SHALL show an `Alert` and SHALL NOT hide the balance or the ledger.

#### Scenario: Seller payout: The history shows the status and the reject reason
- **WHEN** a seller with a completed payout and a payout rejected with the reason WRONG_ACCOUNT opens the wallet
- **THEN** the history shows both rows, the second with "Bị từ chối" and "Lý do: thông tin tài khoản nhận tiền chưa đúng."
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/payoutHistory.test.tsx` `lists the payouts with their status and reject reason`

#### Scenario: Seller wallet: A paid payout names its day and its code
- **WHEN** the history has a payout that waits, one in PROCESSING with a transfer code and one that was transferred on 6/1/2027 with the code "AGR0TEST0TEST01"
- **THEN** only the third shows "6/1/2027" as the day of the transfer and "Mã chuyển khoản: AGR0TEST0TEST01", and the second reads "Đang xử lý"
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/payoutHistory.test.tsx` `names the day and the code of a transfer only after it was made`; `apps/seller/src/lib/gateway/payment.test.ts` `maps the reasons and the transfer of a payout and drops the account details`

#### Scenario: Seller wallet: A failed payout says why
- **WHEN** one payout failed with NAME_MISMATCH and another was returned by the bank after its transfer
- **THEN** both read "Không thành công" with their own reason, and only the second still shows the day and the transfer code
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/payoutHistory.test.tsx` `says why a payout failed`; `apps/seller/src/features/seller/domain/payout.test.ts` `has a reason in words for every code`

#### Scenario: Seller payout: A failed history leaves the wallet usable
- **WHEN** `ListPayoutHistory` fails
- **THEN** the page shows an error for the history and still shows the balance and the ledger
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/payoutHistory.test.tsx` `a failed payout history leaves the balance and the ledger visible`

### Requirement: A typed dong amount is sent exactly or refused

The listing price, the variant price, the combo price, the ad budget and the bid SHALL be whole numbers of dong that a
JavaScript number holds exactly. The listing price and the variant price SHALL be at most 1,000,000,000,000. The money fields of the forms SHALL take digits only; the listing form SHALL name a variant price that is not whole, and `saveListingAction`, `createBundleAction` and `createAdCampaignAction` SHALL refuse it with a message before
any call. No amount SHALL be cut or rounded. A variant without its own price SHALL be sent with 0, which means the price of the
listing.

#### Scenario: A fraction is refused before any call

- **WHEN** a seller submits 500.4, 500.5, 29990.9 or 9007199254740993 as any of these amounts
- **THEN** the action returns `ok: false` with a message and the service gets no request
- **VERIFIED BY**: `apps/seller/src/features/seller/amounts.property.test.ts` `%s is refused with a message and nothing is sent`, `apps/seller/src/features/seller/amounts.property.test.ts` `any typed amount is sent exactly or refused`

#### Scenario: A whole amount is sent unchanged

- **WHEN** a seller submits 500, 501, 29999 or 29990001 as any of these amounts, 1000000000000 as a listing or variant price, or 9007199254740991 as any other of them
- **THEN** the request holds exactly that amount
- **VERIFIED BY**: `apps/seller/src/features/seller/amounts.property.test.ts` `%s is sent unchanged`

#### Scenario: The form names the field with the fraction

- **WHEN** a listing holds a second variant that costs 1000.5, or the combo or ad rules get 100.5, a budget of 5000.5 and a bid of 500.5
- **THEN** the message is on that field, the other variant has no error, and no request is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `names a fraction at the variant that has it and sends no request`, `apps/seller/src/features/seller/SellerForms.test.tsx` `names a fraction in the combo price and sends nothing`, `apps/seller/src/features/seller/SellerForms.test.tsx` `names a fraction in the ad budget and in the bid and sends nothing`

### Requirement: The listing form names a value over its limits

The listing form SHALL link a message to the field of a listing or a variant whose price is above 1,000,000,000,000, whose
initial stock is not a whole number from 0 to 2,147,483,647, or whose stock after the typed change is above 2,147,483,647, and
SHALL send no request. `saveListingAction` SHALL refuse such a price or initial stock before any call.

#### Scenario: The form names the listing price or stock over a maximum

- **WHEN** a seller submits 1000000000001 as the listing price, 2147483648 as the initial stock, or a change of a saved listing that makes its stock 2147483648, and then the maximum
- **THEN** the first submit shows "Giá tối đa là 1.000.000.000.000đ.", "Tồn kho tối đa là 2.147.483.647." or "Tồn kho sau điều chỉnh tối đa là 2.147.483.647." at the field and sends nothing, and the second submit is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.limits.test.tsx` `names the %s over the maximum and sends the maximum`

#### Scenario: The action refuses an initial stock outside the limits

- **WHEN** `saveListingAction` gets a new listing with stock 2147483648 or 1.5, and then with 2147483647
- **THEN** the first two return a message for the stock and call no service, and the last is sent unchanged
- **VERIFIED BY**: `apps/seller/src/features/listing/listingLimits.test.ts` `the initial stock %s is refused before any call`, `apps/seller/src/features/listing/listingLimits.test.ts` `the highest initial stock is sent unchanged`

#### Scenario: The form names the variant over a maximum

- **WHEN** a seller types 1000000000001 as the price or 2147483648 as the stock of the second variant and submits, and then types 1000000000000 or 2147483647
- **THEN** the first submit shows "Giá phân loại tối đa là 1.000.000.000.000đ." or "Tồn kho phân loại phải là số nguyên từ 0 đến 2.147.483.647." at that field only and sends nothing, and the second submit is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.variantLimits.test.tsx` `names a variant over the maximum at %s and sends the maximum`

#### Scenario: The form names a stock change over the maximum

- **WHEN** a seller adds 2, and then 1, to a saved variant with stock 2147483646
- **THEN** the first submit shows "Tồn kho sau điều chỉnh tối đa là 2.147.483.647." at the field and sends nothing, and the second submit sends the change of 1
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.variantLimits.test.tsx` `names a stock change that takes a saved variant over the maximum`

#### Scenario: The action refuses a variant stock outside the limits

- **WHEN** `saveListingAction` gets a new variant with stock 2147483648, 1.5 or -1, for a new and for a saved listing, and then with 2147483647
- **THEN** the first three return the message for the variant stock and call no service, and the last is sent unchanged
- **VERIFIED BY**: `apps/seller/src/features/listing/variantLimits.test.ts` `the stock of a new variant of a %s listing has a maximum`

### Requirement: The seller order detail shows bundle lines

The items table of the seller order detail, and of the packing slip, SHALL show the tag "Combo" on every line with a `bundle_id`, and "Giảm giá combo" with the `bundle_discount` of the line when it is above zero. The line total SHALL be unit price times quantity minus `bundle_discount`, so the line totals add up to the goods amount of the order. A line without a bundle SHALL show neither.

#### Scenario: Order visibility: A mixed order shows which lines belong to a bundle
- **WHEN** a seller opens an order with two bundle lines and one plain line, on the order page and on the print page
- **THEN** both bundle lines show "Combo" and their own discount, the plain line shows neither, and the line totals add up to "Tiền hàng"
- **VERIFIED BY**: `apps/seller/src/features/seller/OrderDetailView.test.tsx` `tags the bundle lines of a mixed order and the line totals add up to the goods amount`, `apps/seller/src/app/seller/orders/print/page.test.tsx` `prints the bundle tag and discount on the slip`

#### Scenario: Order visibility: The order view carries the bundle of a line
- **WHEN** an order with a bundle line and a plain line is mapped to the shared order view
- **THEN** the bundle line has its `bundle_id` and `bundle_discount`, and the plain line has an empty id and a discount of 0
- **VERIFIED BY**: `packages/web/contract/src/views/orders.test.ts` `Order visibility: ViewOrderItem carries the bundle id and discount`

### Requirement: The listing form checks and announces the size of an image

Choosing an image in the listing form SHALL request an upload URL with the type, the size in bytes and the name of the file. An image
above 10 MB SHALL show "Kích thước file không vượt quá 10MB." and an empty file "File ảnh không có dữ liệu.", and neither SHALL cause
a request. The server action SHALL apply the same rule before it calls the gateway.

#### Scenario: Listing form: An image is requested with its size
- **WHEN** a seller picks a valid image in the listing form
- **THEN** the action gets its type, size and name, and `GetImageUploadUrl` is called with `size_bytes` equal to the size of the file
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `upload PUT carries the requested content type`; `apps/seller/src/features/listing/actions.test.ts` `returns the presigned fields on success`; `apps/seller/src/lib/gateway/listings.contract.test.ts` `getImageUploadUrl announces the type and the size of the image`

#### Scenario: Listing form: An image outside the limit is refused before any request
- **WHEN** a seller picks an image of 10 MB + 1 byte, then an empty one, or the server action is called with such a size
- **THEN** the matching error is shown and no upload URL is requested
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `an image above 10 MB or without content asks for no upload URL`; `apps/seller/src/features/listing/actions.test.ts` `an image above 10 MB or without content gets no upload URL`

### Requirement: The seller edits price and stock in the product table

The product table SHALL have a button "Sửa nhanh" that turns price and stock of every product of the page, and of their variants, into
inputs. The stock SHALL be sent as the typed value minus the shown one. Changed rows SHALL be marked, and one bar SHALL save or discard all
changes. After a save, saved rows SHALL show the stored values and refused rows SHALL keep the typed value with the reason and the stored
value. While a save has no answer the seller SHALL only be able to send the same save again.

#### Scenario: Quick edit: three products are saved at once and one conflict stays on its row
- **GIVEN** a seller with three published products on `/seller`, one of which got another price in a second tab
- **WHEN** the seller opens "Sửa nhanh", changes the price of all three and saves
- **THEN** two rows are saved, the third shows the conflict and the stored price, and the product page of a saved product shows its new price to a buyer

#### Scenario: Quick edit: only changed rows are sent
- **WHEN** the seller changes the price of one product and the stock of one variant from 5 to 8 and presses Enter
- **THEN** the save has two updates, the price with the shown price and the stock as a delta of 3 with the shown stock
- **VERIFIED BY**: `apps/seller/src/features/seller/QuickEditTable.test.tsx` `sends only the changed rows, stock as a difference`

#### Scenario: Quick edit: results stay on their rows
- **WHEN** the answer has `OK` for one row and `CONFLICT` for another
- **THEN** the first row shows its stored values and "Đã lưu", and the second keeps the typed price with the reason and the stored price
- **VERIFIED BY**: `apps/seller/src/features/seller/QuickEditTable.test.tsx` `keeps a refused row with its reason and the stored value`

#### Scenario: Quick edit: a save without an answer is sent again unchanged
- **WHEN** the save gets no answer
- **THEN** the inputs are locked, and "Gửi lại" sends the same updates with the same key
- **VERIFIED BY**: `apps/seller/src/features/seller/QuickEditTable.test.tsx` `sends the same save with the same key after a lost answer`, `apps/seller/src/features/seller/offerActions.test.ts` `tells a lost answer from a refusal`

#### Scenario: Quick edit: a wrong value is not sent
- **WHEN** the seller types a price of 0, a price with a fraction, or a stock of -1
- **THEN** the message is at the field and no request is sent
- **VERIFIED BY**: `apps/seller/src/features/seller/QuickEditTable.test.tsx` `names a wrong value at its field and sends nothing`

#### Scenario: Quick edit: leaving with changes asks first
- **WHEN** the seller has changes and follows a link or closes the tab
- **THEN** the browser asks first, and it does not ask after the changes are discarded
- **VERIFIED BY**: `apps/seller/src/features/seller/QuickEditTable.test.tsx` `asks before leaving with changes`

#### Scenario: Quick edit: a locked product cannot be edited
- **WHEN** a product of the page is banned or held
- **THEN** its inputs are disabled
- **VERIFIED BY**: `apps/seller/src/features/seller/QuickEditTable.test.tsx` `locks the inputs of a banned product`

### Requirement: The wallet explains a debt

While the balance of the seller is below 0, `/seller/wallet` SHALL show a card with the debt, the day on which it opened, its cause in words, a link to the order when the cause has one, and that the next sales will cover it. The amount SHALL be the balance and never the highest debt. After a repayment or a write-off of a part the card SHALL stay with the rest, and no text SHALL say that the debt is gone. When the answer has no cause, the card SHALL keep the amount and SHALL say that the reason could not be loaded. With a balance of 0 or more there SHALL be no card. When the balance cannot be read, the page SHALL say so and SHALL NOT say or suggest that there is no debt. A notice about the wallet SHALL open this page, and the description of the inbox SHALL name the wallet.

#### Scenario: Seller wallet: A debt names its cause and its order
- **WHEN** a seller has a balance of -199000 since 3/1/2027 because of the refund of an order
- **THEN** the card says "Đang nợ 199.000đ từ 3/1/2027", "Lý do: khoản hoàn cho người mua." with a link to the order, and "Tiền bán hàng tiếp theo sẽ bù vào khoản này. Nếu muốn trả ngay, hãy liên hệ Agora."
- **VERIFIED BY**: `apps/seller/src/features/seller/WalletDebtCard.test.tsx` `names the debt, its day, its cause and its order`; `apps/seller/src/lib/gateway/payment.test.ts` `maps the debt of a wallet`

#### Scenario: Seller wallet: A debt without its cause keeps its amount
- **WHEN** the balance is -199000 and the answer has no debt, and in another case a cause that this build does not know and no order
- **THEN** the first card says "Đang nợ 199.000đ" and "Chưa tải được lý do.", and the second "Lý do: chưa rõ lý do." without a link
- **VERIFIED BY**: `apps/seller/src/features/seller/WalletDebtCard.test.tsx` `keeps the amount when the cause is missing`

#### Scenario: Seller wallet: A part that is written off leaves the card
- **WHEN** Agora writes off 5000 of a debt of 20000
- **THEN** the card says "Đang nợ 15.000đ" with the same day and cause, and the ledger has the line "Agora xóa nợ" with "5.000đ"
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `keeps the debt card after a part was written off`

#### Scenario: Seller wallet: No debt, no card
- **WHEN** the balance is 0, or above 0
- **THEN** the page has no card about a debt
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `shows no debt card from a balance of 0`

#### Scenario: Seller wallet: A balance that was not read is not "no debt"
- **WHEN** `GetWalletBalance` fails and the other reads succeed
- **THEN** the page says "Không tải được số dư ví." with "Thử lại", shows no amount for it, no debt card and no payout button, and the payout history and the ledger stay
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `a failed balance does not read as no debt`

#### Scenario: Seller wallet: A notice about the wallet opens it
- **WHEN** the seller opens the inbox and follows a notice with the link `/seller/wallet`
- **THEN** the description of the inbox names the wallet, and the link is the wallet page of the seller app
- **VERIFIED BY**: `apps/seller/src/app/notificationLinks.contract.test.ts` `the notification link %s opens the page %s`; `apps/seller/src/app/seller/notifications/page.test.tsx` `names the wallet in its description`

#### Scenario: Seller wallet: Nobody reads the debt of another seller
- **WHEN** a seller opens `/seller/wallet?seller=<another seller>`, and a guest opens the page
- **THEN** every read names the id of the session, and the guest is redirected to login before any read
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `reads only the wallet of the session`, `apps/seller/src/app/seller/wallet/wallet.test.tsx` `guest is redirected to login`; `contexts/payment/payment/internal/rpc/debts_test.go` `TestDebtsNeedWalletView`

### Requirement: The product list has its own page

`/seller/products` SHALL show the product table under the title "Tất cả sản phẩm" with the action "Thêm sản phẩm". The menu and the links back from a listing SHALL lead to it.

#### Scenario: The product list is opened

- **WHEN** a seller opens `/seller/products`
- **THEN** the title reads as the menu entry and the page offers to add a product
- **VERIFIED BY**: `apps/seller/src/app/seller/products/page.test.tsx` `is titled like its menu entry and offers to add a product`

#### Scenario: The overview has no product table

- **WHEN** a seller opens `/seller`
- **THEN** the page does not show a product table or a product search
- **VERIFIED BY**: `apps/seller/src/app/seller/(dashboard)/page.test.tsx` `leaves the product list to its own page`

#### Scenario: A person without the seller scope gets no product list

- **WHEN** a person without `listing.write` is not allowed on `/seller/products`
- **THEN** no row is shown and `listing` is not called
- **VERIFIED BY**: `apps/seller/src/app/seller/products/page.test.tsx` `[A principal without the seller scope is denied] no rows and no listing call`

#### Scenario: An old list address leads to the product page

- **WHEN** a seller opens `/seller` with `q`, `status`, `page` or `cursor` in the address
- **THEN** the seller is sent to `/seller/products` with the same query
- **VERIFIED BY**: `apps/seller/next.config.test.ts` `sends the old list address of the overview to the product page`

### Requirement: Every seller page has one page header

Every seller page SHALL draw its title with the shared `PageHeader`, with a back link on a page below a list.

#### Scenario: No page draws its own title

- **WHEN** the seller pages are read
- **THEN** each uses `PageHeader` and none is left without it or with its own `h1`
- **VERIFIED BY**: `apps/seller/src/app/seller/pageHeaders.test.ts` `every seller page draws its title with PageHeader`

### Requirement: The seller menu is grouped

The menu SHALL list every seller page once, in a named group, under the title of the page. The folded state SHALL come from a cookie that the server reads.

#### Scenario: The menu groups the pages

- **WHEN** the menu is drawn
- **THEN** each page stands once, not twice, in its group under its title
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerShell.test.tsx` `names its groups and gives each page one entry with its own title`

#### Scenario: A listing page marks the product list

- **WHEN** a seller is on the edit or reviews page of a listing
- **THEN** the product list is current and the overview is not
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerShell.test.tsx` `treats %s as part of the product list`

#### Scenario: The server draws the menu folded

- **WHEN** a seller with the folded cookie opens a page
- **THEN** the menu is drawn folded, without a jump
- **VERIFIED BY**: `apps/seller/src/app/seller/layout.test.tsx` `draws the menu folded from the cookie`

### Requirement: Seller lists read as blocks on a phone

Below `md` every seller table SHALL show a row as a block with the header names as labels and its action at the end, full width.

#### Scenario: An order row on a phone

- **WHEN** the order list is drawn at 375px
- **THEN** a row is a block that does not scroll sideways
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerOrdersTable.test.tsx` `stacks the order rows on a phone`

#### Scenario: Every seller table stacks

- **WHEN** the seller tables are read
- **THEN** each of them is drawn stacked below `md`
- **VERIFIED BY**: `apps/seller/src/app/seller/lists.test.ts` `every seller table stacks on a phone`

### Requirement: Seller lists can be paged back one step

A cursor list SHALL offer "Trang đầu", "Trang trước" and "Trang sau" with the page number, the way back kept in the URL.

#### Scenario: Back one page

- **WHEN** a seller is on page 3 of a cursor list
- **THEN** "Trang trước" leads to page 2 and not to page 1
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerPagination.test.tsx` `offers the previous page of a cursor list`

#### Scenario: A bad cursor stack is rejected

- **WHEN** a seller opens a cursor list with an invalid way back in the URL
- **THEN** a way back without a position is rejected and the first page is shown
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerPagination.test.tsx` `drops an invalid way back`

#### Scenario: Marketing lists go back

- **WHEN** a seller is on a later page of the flash sales
- **THEN** "Trang trước" leads to the page before, with the same tab and status
- **VERIFIED BY**: `apps/seller/src/app/seller/marketing/page.test.tsx` `pages the flash sales back one step`

#### Scenario: Notices have numbered pages

- **WHEN** a seller is on page 2 of the notices
- **THEN** the pager of the other seller lists offers page 1
- **VERIFIED BY**: `apps/seller/src/app/seller/notifications/page.test.tsx` `offers numbered pages of the notices`

### Requirement: One look for status and filters

Seller lists SHALL show a status with `StatusTag` and choose a filter with `FilterBar` or the shared tabs. The order list SHALL offer a tab for cancelled orders.

#### Scenario: A status is a tag with a meaning

- **WHEN** a seller list shows a status
- **THEN** it is a `StatusTag`, coloured by what the status means
- **VERIFIED BY**: `apps/seller/src/app/seller/lists.test.ts` `every status on a list is a StatusTag`

#### Scenario: Cancelled orders have a tab

- **WHEN** a seller chooses "Đã hủy" on the order list
- **THEN** cancelled orders are asked for and not the others
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `offers a tab for cancelled orders`

#### Scenario: An unknown order tab is rejected

- **WHEN** a seller opens the order list with an invalid status
- **THEN** the invalid value is rejected and the tab of all orders is chosen
- **VERIFIED BY**: `apps/seller/src/app/seller/orders/(list)/orders.test.tsx` `rejects an unknown status tab`

### Requirement: The payout form offers the account of the last payout

While `GetSellerWallet` answers `last_account`, the payout dialog SHALL offer it, masked as received, chosen by default, beside "Tài khoản khác". With the saved account chosen, `RequestPayout` SHALL carry only `account_of_payout_id` for the account. A refused payout SHALL stand in the dialog with no error toast. When the read fails, the form SHALL ask for the account.

#### Scenario: Saved account: The last account is offered

- **WHEN** a seller with an earlier payout opens "Rút tiền" and confirms
- **THEN** the masked account is chosen and only the amount and the earlier payout are sent
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/wallet.test.tsx` `offers the account of the last payout in the form`, `apps/seller/src/features/seller/PayoutButton.test.tsx` `offers the account of the last payout and sends only its payout`

#### Scenario: Saved account: Another account can be typed

- **WHEN** the seller chooses "Tài khoản khác"
- **THEN** the three fields are asked and sent
- **VERIFIED BY**: `apps/seller/src/features/seller/PayoutButton.test.tsx` `takes another account when the seller asks for it`

#### Scenario: Saved account: The request names the earlier payout

- **WHEN** the action sends a payout to a saved account and it is refused as not found
- **THEN** the request holds `account_of_payout_id` without bank fields and the answer is definite
- **VERIFIED BY**: `apps/seller/src/features/seller/payout.contract.test.ts` `requestPayout to the account of an earlier payout`

### Requirement: The listing form carries brand, origin and weight

The listing form, new and edit, SHALL offer the brand as a choice of the `ListBrands` list or a typed name of at most 50 characters, the country of origin as a choice of the codes that `listing` accepts, and the weight in grams as a whole number from 1 to 1,000,000. None is required. Every save MUST send the four values, because `UpdateListing` replaces them.

#### Scenario: The picked attributes are sent

- **WHEN** a seller picks a brand and a country, types a weight and saves
- **THEN** the save carries the brand code, the country code and the grams
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `sends the picked brand, origin and weight`, `apps/seller/src/lib/gateway/listings.test.ts` `%s sends brand, origin and weight`, `apps/seller/src/lib/gateway/listings.test.ts` `maps the attributes of a listing and lists the brands`, `apps/seller/src/features/listing/listingAttributes.test.ts` `passes brand, origin and weight to the update`

#### Scenario: A brand outside the list is sent as text

- **WHEN** a seller chooses "Thương hiệu khác" and types a name
- **THEN** the save carries the typed name and no brand code
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `sends a brand that is not in the list as text`

#### Scenario: An edit keeps the saved attributes

- **WHEN** a seller saves an edited listing without touching its attributes, also when the lists could not be read
- **THEN** the save carries the saved brand, country and weight
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `sends the saved attributes of an edited listing unchanged`

#### Scenario: A weight outside the limit is refused at its field

- **WHEN** a seller types 0, 1.5 or 1000001 grams and saves
- **THEN** the field shows the limit and nothing is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `names the weight %s and sends nothing`, `apps/seller/src/features/listing/listingAttributes.test.ts` `refuses a weight outside the limit before any call`

#### Scenario: The origin list is the list of the service

- **WHEN** the form offers countries of origin
- **THEN** they are the codes that `listing` accepts, with Vietnam first
- **VERIFIED BY**: `apps/seller/src/features/listing/countries.test.ts` `offers exactly the codes the service accepts, Vietnam first`

#### Scenario: A typed brand without a name is refused

- **WHEN** a seller chooses "Thương hiệu khác", leaves the name empty and saves
- **THEN** the name field is marked and nothing is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `requires the name of another brand`

#### Scenario: A weight that is not digits is refused

- **WHEN** a seller types 1e or 1.000 as the weight and saves
- **THEN** the field keeps the text and nothing is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `does not empty or shrink the weight %s`

### Requirement: The listing form shows its limits

The title, the description and a typed brand SHALL show the number of characters against the limit of `FIELD_LIMITS`, and the SKU SHALL take no more than its limit.

#### Scenario: A title over its limit is named

- **WHEN** a seller types a title of 201 characters and saves
- **THEN** the save is refused: the field shows the count and the limit and nothing is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `counts the title and names one over 200 characters`

#### Scenario: The other text fields count

- **WHEN** a seller opens a listing with a description, a typed brand and a variant
- **THEN** the two texts show their counts and the SKU is bounded
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `counts the description and the typed brand and bounds the SKU`

#### Scenario: An SKU with another character is refused

- **WHEN** a seller types "ÁO 01" as the SKU and saves
- **THEN** the SKU is marked and nothing is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `names an SKU with another character and sends nothing`

### Requirement: The listing form writes money with separators

The listing price and the variant price SHALL be typed in a `MoneyField`, which groups the digits, reads the amount back and sends a plain whole number.

#### Scenario: A part of a dong is refused

- **WHEN** a listing holds a variant price that is not whole and the seller saves
- **THEN** the save is refused at that field and no request is sent
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.test.tsx` `names a fraction at the variant that has it and sends no request`

#### Scenario: A typed price is grouped

- **WHEN** a seller types a price and a variant price
- **THEN** both are shown grouped and the price is sent as digits
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `groups the price and the variant price and sends plain numbers`

### Requirement: A failed save of the listing form leads to the first wrong field

After a submit that the form or the service refuses for a field, the focus SHALL be on the first wrong field; without a wrong
field it SHALL be on the `Alert` of the refusal.

#### Scenario: The form refuses a field

- **WHEN** a seller submits without a category
- **THEN** the category has the focus
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `moves the focus to the first wrong field of a failed submit`

#### Scenario: The service refuses a field

- **WHEN** the answer of a save names the price
- **THEN** the price has the focus
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `moves the focus to the field the server refused`

#### Scenario: A refusal of the service stands at its field

- **WHEN** the service refuses the brand, the origin, the weight, the price or an SKU
- **THEN** its words stand at that field, for a taken SKU on the variant that has it
- **VERIFIED BY**: `apps/seller/src/features/listing/actions.test.ts` `%s names its field`, `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `puts a taken SKU on its variant`, `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `puts a refused brand on the brand choice`

#### Scenario: A refusal without a field has the focus

- **WHEN** a save is refused without naming a field, or gets no answer
- **THEN** the `Alert` with the words has the focus
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `moves the focus to the refusal that names no field`, `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `shows a save that never answered`

### Requirement: The listing form warns before unsaved work is lost

While the listing form differs from what was last saved, closing the tab or following a link SHALL ask first. The back button is not covered.

#### Scenario: A change makes the form ask

- **WHEN** a seller changes a saved listing and saves it
- **THEN** the form asks before the save and not after it
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `warns only after a change and is quiet after the save`

#### Scenario: A created listing leaves nothing to ask about
- **WHEN** a new listing is created while a variant row that was not sent holds input
- **THEN** closing the tab and following a link of the result ask nothing
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `does not make the form ask after the listing is created`

#### Scenario: A variant row that will not be sent is marked
- **WHEN** a new variant row holds a SKU, a price or stock and no option
- **THEN** the row says before the save that it will not be saved
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `is marked before the save once it holds input`

#### Scenario: Cancel asks

- **WHEN** a seller changes a field and chooses "Hủy"
- **THEN** the form asks before it leaves
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `asks before Hủy drops a change`

#### Scenario: A failed save keeps the warning

- **WHEN** a save is refused
- **THEN** the form still asks
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `keeps warning when the save fails`

#### Scenario: An unsent variant row keeps the warning

- **WHEN** a seller saves an edit while a variant row without an option holds an SKU, a price or a stock
- **THEN** the form still asks
- **VERIFIED BY**: `apps/seller/src/features/listing/ListingForm.attributes.test.tsx` `keeps asking while an unsent row holds typed values`

### Requirement: The other seller forms keep typed work and lead to the wrong field

The shop profile, voucher, flash sale, ad and combo forms SHALL ask before a link or a closed tab drops typed work, and after a
refused submit SHALL put the focus on the first wrong field.

#### Scenario: Leaving a form with work in it asks first

- **WHEN** a seller types in one of the five forms and closes the tab
- **THEN** the browser is asked to confirm
- **VERIFIED BY**: `apps/seller/src/features/seller/sellerFormRules.test.tsx` `asks before the %s form is left with work in it`

#### Scenario: A refused submit focuses the first wrong field

- **WHEN** a seller submits one of the five forms with a wrong field
- **THEN** that field has the focus
- **VERIFIED BY**: `apps/seller/src/features/seller/sellerFormRules.test.tsx` `of the %s form gets the focus`, `apps/seller/src/features/seller/sellerFormRules.test.tsx` `of the shop profile form gets the focus`

### Requirement: The other seller forms write money and limits by one rule

Every money field of these forms SHALL be a `MoneyField`. A voucher code SHALL be 3 to 32 letters and digits, a percent a whole
number from 1 to 100, and the lengths SHALL come from `FIELD_LIMITS` with a counter.

#### Scenario: A typed amount is grouped

- **WHEN** a seller types 1500000 in a money field
- **THEN** it shows 1.500.000
- **VERIFIED BY**: `apps/seller/src/features/seller/sellerFormRules.test.tsx` `groups the digits of the money field %#`

#### Scenario: A wrong code or percent is named before any call

- **WHEN** a seller submits the code "a b" with 10.5 percent
- **THEN** both fields are named and nothing is sent
- **VERIFIED BY**: `apps/seller/src/features/seller/sellerFormRules.test.tsx` `refuses a voucher code with another character and a part percent`

#### Scenario: A combo name over its limit is named

- **WHEN** a seller types a combo name of 121 characters and submits
- **THEN** the field shows the count and the limit
- **VERIFIED BY**: `apps/seller/src/features/seller/sellerFormRules.test.tsx` `refuses a combo name over its limit and counts it`, `apps/seller/src/features/seller/sellerFormRules.test.tsx` `counts the tagline`

### Requirement: A failure of a seller form is shown once

A refused save SHALL stand in an `Alert` or at its field, without an error toast. A success SHALL be confirmed once. The text of
a thrown upload error and an HTTP status SHALL NOT be shown.

#### Scenario: A refused save has no toast

- **WHEN** saving the shop profile is refused
- **THEN** the words stand in the form and no error toast appears
- **VERIFIED BY**: `apps/seller/src/features/seller/sellerFormRules.test.tsx` `shows a refused save once, where the seller decided`

#### Scenario: A created voucher is confirmed

- **WHEN** a seller creates a voucher
- **THEN** a success toast says so
- **VERIFIED BY**: `apps/seller/src/features/seller/sellerFormRules.test.tsx` `confirms a created voucher`

#### Scenario: A thrown upload error has one text

- **WHEN** an upload throws
- **THEN** the field says "Tải tệp thất bại, vui lòng thử lại."
- **VERIFIED BY**: `apps/seller/src/features/seller/sellerFormRules.test.tsx` `never shows the text of a thrown upload error`

#### Scenario: A refused bulk send has no toast
- **WHEN** the bulk send of orders is refused, or some of its orders cannot be sent
- **THEN** the dialog or the result list says so and no error toast appears
- **VERIFIED BY**: `apps/seller/src/features/seller/BulkShipModal.test.tsx` `keeps a refused send in the dialog, without a toast`, `apps/seller/src/features/seller/BulkShipModal.test.tsx` `failed rows stay selected`

#### Scenario: A failed mark-all has no toast
- **WHEN** marking all notifications as read fails
- **THEN** a message stands above the list and no error toast appears
- **VERIFIED BY**: `apps/seller/src/features/seller/NotificationList.test.tsx` `shows why a mark of all failed`

### Requirement: The overview links to the product list

The quick actions of `/seller` SHALL link to the product list.

#### Scenario: The product list is one tap away

- **WHEN** a seller opens the overview
- **THEN** a quick action links to `/seller/products`, so it is reached without the menu
- **VERIFIED BY**: `apps/seller/src/features/seller/sellerFormRules.test.tsx` `link to the product list`
