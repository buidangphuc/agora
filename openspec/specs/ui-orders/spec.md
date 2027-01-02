# ui-orders Specification

## Purpose
Defines the order screens of `buyer`: the order list (`/account/orders`) and the order detail
(`/account/orders/[id]`), built from the `ui-components` set following the Ant Design Pro List and Advanced
Profile templates, with the order timeline, status badge and return (RMA) flow.

## Requirements

### Requirement: The order list is a server-rendered Basic List with status tabs and pagination in the URL

`/account/orders` SHALL be a server component. The list filter and page SHALL live in `searchParams`
(`?status=all|pending|paid|shipped|completed|cancelled&page=<n>`, default `all` and `1`), 10 orders per page.
The page SHALL call `listBuyerOrders()` once, filter by status and slice on the server. An unknown `status`
SHALL behave as `all`; a `page` beyond the last page SHALL clamp to the last page. Only the tab bar
(`OrderStatusTabs`) is a client island; `Pagination` renders as links. Each tab SHALL show its order count.
Unauthenticated users SHALL be redirected to `/login`.

#### Scenario: Selecting a status tab updates the URL and the list

- **WHEN** a buyer with orders in several statuses opens `/account/orders` and selects the "Đã hoàn thành" (completed)
  tab
- **THEN** the URL becomes `/account/orders?status=completed`, only completed orders are listed, and `page`
  is reset to 1
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/orders/(list)/page.test.tsx` `filters by status and keeps the status in pagination links`

#### Scenario: The list state survives reload and back navigation

- **WHEN** a buyer opens `/account/orders?status=paid&page=2`, then reloads, or navigates away and back
- **THEN** the same tab is active and the same page of orders is shown
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/orders/(list)/page.test.tsx` `filters by status and keeps the status in pagination links`

#### Scenario: Pagination links page through the filtered list

- **WHEN** a buyer has 23 orders and opens `/account/orders`
- **THEN** 10 orders are shown with a `Pagination` of 3 pages, and following the "3" link shows the last 3
  orders at `?page=3`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/orders/(list)/page.test.tsx` `renders tabs with counts, 10 rows and a 3-page pagination`

#### Scenario: An invalid query falls back safely

- **WHEN** a buyer opens `/account/orders?status=bogus&page=99`
- **THEN** the "all" tab is active and the last page of orders is shown, with no error
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/orders/(list)/page.test.tsx` `falls back to all for an invalid query without an error`

#### Scenario: A guest is redirected

- **WHEN** an unauthenticated visitor opens `/account/orders`
- **THEN** they are redirected to `/login`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/orders/(list)/page.test.tsx` `redirects a guest to /login`

### Requirement: Order rows show status, items and actions with pending feedback

Each order row SHALL be a `Card` showing the `OrderStatusBadge`, item rows (`Image` thumbnail, title, variant,
quantity, `PriceTag`), the order total and actions: "Xem chi tiết" (link to `/account/orders/[id]`), "Mua
lại", "Hủy đơn" (only where cancel is offered today) and "Đánh giá" (opens the existing `ReviewModal`).
"Mua lại" and cancel SHALL be Server Actions returning `{ ok, error?, data? }` that call `revalidatePath`; each
SHALL show a pending state (`isLoading`, width preserved), disable the row's actions while pending, and show a
success toast or a message in place. Cancel confirmation SHALL be a `Modal`, not `window.confirm`. The client SHALL NOT keep a
local copy of the orders array.

#### Scenario: Reordering shows pending then success

- **WHEN** a buyer clicks "Mua lại" on an order
- **THEN** the button shows a spinner with its width unchanged and is disabled, and on success a success toast
  appears and the buyer lands on `/cart`
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderActionButtons.test.tsx` `shows pending, then toasts and goes to the cart`, `packages/web/ui/src/ui.test.tsx` `keeps the label in layout under the spinner so the width does not change`, `contexts/ordering/order/internal/order/cart_test.go` `TestCartService_Reorder_ReAddsItems`, `contexts/ordering/order/internal/order/cart_test.go` `TestCartService_Reorder_NotYourOrder`, `contexts/ordering/order/internal/rpc/cart_reorder_test.go` `TestReorderReturnsTheCallersCart`, `apps/buyer/src/lib/gateway/cart.contract.test.ts` `reorder`

#### Scenario: Reorder failure is reported and recoverable

- **WHEN** the reorder action returns `{ ok: false, error }`
- **THEN** a message in place shows the error, the button becomes enabled again, and the buyer stays on the list
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cart_test.go` `TestCartService_Reorder_DeletedListingFails`, `apps/buyer/src/features/order/OrderActionButtons.test.tsx` `toasts the error and stays put on failure`

#### Scenario: Cancelling an order uses a confirmation Modal

- **WHEN** a buyer clicks "Hủy đơn" on a cancellable order and confirms in the `Modal`
- **THEN** the confirm button shows a pending state and the Modal cannot be dismissed, then a success toast
  shows, the Modal closes and the order's badge reads "Đã hủy" from the revalidated server data
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderActionButtons.test.tsx` `calls cancelOrderAction once, with a pending state, then closes and toasts`, `apps/buyer/src/features/order/actions.test.ts` `cancel sends the reason code`

#### Scenario: Cancel failure keeps the Modal open

- **WHEN** the cancel action returns `{ ok: false, error }`
- **THEN** a message in place shows and the Modal stays open with the confirm button enabled
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderActionButtons.test.tsx` `keeps the Modal open and enabled when the action fails`, `contexts/ordering/order/internal/order/transitions_test.go` `TestAllowedFrom_MatchesTheTableForEveryPair`

### Requirement: Order screens show only real data

Order rows SHALL show the name of the shop of the order's seller (read from `shop` with `BatchGetShops`), falling back to "Shop #" followed by the first 6 characters of the seller id only when the name is
empty. Order screens SHALL NOT render invented values (delivery estimates, carrier names, shop stats, ratings
or badges not present in the order, parcel or saga responses; the one carrier name is the platform's shipping brand); a block with no data SHALL be hidden or show
`Empty`.

#### Scenario: Order row shows the real shop name

- **WHEN** the shop of an order's seller is named "Cửa hàng Hoa Mai"
- **THEN** the order row shows "Cửa hàng Hoa Mai" and not "Shop #"
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderList.test.tsx` `shows the real shop display name`, `apps/buyer/src/app/(shop)/account/orders/(list)/page.test.tsx` `looks up shop names only for the visible orders`, `apps/buyer/src/lib/gateway/shops.test.ts` `makes one call for two sellers and maps names`, `apps/buyer/src/lib/gateway/shops.contract.test.ts` `shop names read a generated BatchGetShopsResponse`

#### Scenario: Empty shop name falls back

- **WHEN** the seller has no shop or its name is empty
- **THEN** the order row shows "Shop #" followed by the first 6 characters of the seller id
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderList.test.tsx` `falls back to Shop #<6 chars> for an empty name`

#### Scenario: A missing parcel and an outage read differently

- **WHEN** `GetTracking` answers `NOT_FOUND`, `UNAVAILABLE`, only a parcel back to the shop, and a parcel to the buyer
- **THEN** the app reads a parcel still awaited, a journey that did not load, a parcel still awaited, and the parcel
- **VERIFIED BY**: `apps/buyer/src/lib/gateway/orders-tracking.test.ts` `tells a missing parcel from an outage`

### Requirement: OrderStatusBadge is the single status presentation

`OrderStatusBadge` SHALL be a `Tag`-based component used wherever an order status is shown (list rows, detail header).
The stage of a cancel, a return or a refund SHALL be shown by the badge of the shared card `UndoCard`, test id `undo-badge`,
which owns the tone of a stage. Both badges SHALL map their value, `OrderStatus` (PENDING, PAID, SHIPPED, COMPLETED,
CANCELLED) or `UndoStage`, to semantic tones from design tokens
(warning, info, success, danger, neutral), render the status text (for an order the text of `orderStateText`, which reads "Đã giao" for a SHIPPED order with a delivery time, with the tone of the status; for a stage the short word of `undo-words`), use no emoji, no arbitrary font sizes
(12px), and not use the brand colour. An unknown status or stage SHALL render a neutral tag with its text.

#### Scenario: Statuses map to tones

- **WHEN** `OrderStatusBadge` is rendered for PENDING, SHIPPED, COMPLETED and CANCELLED orders
- **THEN** it renders warning, info, success and neutral tones respectively with the given label text
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderStatusBadge.test.tsx` `maps order statuses to tones`

#### Scenario: Return statuses use the same component

- **WHEN** the returns tab shows a refund whose money arrived and a rejected return
- **THEN** both are drawn by the badge of `UndoCard` with success and danger tones and the test id `undo-badge`, which replaces `return-status`
- **VERIFIED BY**: `packages/web/ui/src/adapters/UndoCard.test.tsx` `tones the badge of every stage`, `apps/buyer/src/features/order/UndoSection.test.tsx` `draws every stage for the buyer`

#### Scenario: An unknown status does not break the row

- **WHEN** an order arrives with an unrecognised status
- **THEN** a neutral badge with the words of an unknown status is rendered and the page does not throw
- **VERIFIED BY**: Vitest `apps/buyer/src/features/order/OrderStatusBadge.test.tsx` › OrderStatusBadge › renders an unknown status as a neutral tag with its text. Not verifiable end to end: the gateway never returns an unrecognised order status, so the state cannot be seeded through the edge.

#### Scenario: Return endings: A return settled outside has its own badge

- **WHEN** `UndoCard` is rendered for the buyer and for the seller for a cash refund that the buyer confirmed
- **THEN** its badge shows the success tone with the text `Đã xong`, not the neutral tag of an unknown stage
- **VERIFIED BY**: `packages/web/ui/src/adapters/UndoCard.test.tsx` `tones the badge of every stage`

#### Scenario: A delivered order reads Đã giao

- **WHEN** the list and the detail show a SHIPPED order with a delivery time and one without
- **THEN** the badge of the first reads "Đã giao" and of the second "Đang giao hàng"
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderList.test.tsx` `the badge reads Đã giao after delivery`; `apps/buyer/src/features/order/OrderDetailView.test.tsx` `the badge reads Đã giao after delivery`

### Requirement: Empty, error and loading states of the list

When the selected tab has no orders, the list SHALL render `Empty` with a recovery action: for `all` a
"Mua sắm ngay" link to `/`; for other tabs a "Xem tất cả đơn hàng" link to `?status=all`. When loading the
list fails, an `Alert type="error"` with a retry action SHALL be shown. The route SHALL provide a
`loading.tsx` whose `Skeleton` matches the tab bar and three order cards. The list SHALL NOT show an empty
state when the load failed.

#### Scenario: A buyer with no orders sees Empty with a shopping action

- **WHEN** a buyer with no orders opens `/account/orders`
- **THEN** an `Empty` block with "Bạn chưa có đơn hàng nào" and a "Mua sắm ngay" link to `/` is shown, and the
  tab counts read 0
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/orders/(list)/page.test.tsx` `shows Empty with zero counts for a buyer with no orders`, `apps/buyer/src/features/order/OrderList.test.tsx` `shows Empty with a shopping action for the all tab`

#### Scenario: An empty tab offers a way back

- **WHEN** a buyer with no cancelled orders opens `?status=cancelled`
- **THEN** an `Empty` block for that tab is shown with a link to `?status=all`

#### Scenario: A failed load shows an Alert with retry

- **WHEN** the order list request fails
- **THEN** an `Alert` with an error message and a "Thử lại" action is shown instead of the empty state
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/orders/(list)/page.test.tsx` `shows an Alert with retry, not the empty state, when the load fails`

#### Scenario: Loading does not shift layout

- **WHEN** the list route is loading
- **THEN** `loading.tsx` renders a `Skeleton` of the same height as the tab bar and the order cards, and the
  content replaces it without moving the footer (CLS = 0)

### Requirement: The order detail follows the Advanced Profile anatomy

`/account/orders/[id]` SHALL be a server component composed of: a header (`Breadcrumb`, "Order #<id>" title,
`OrderStatusBadge`, total `PriceTag`, action buttons); a progress band with a 5-step `Stepper` ("Đã đặt hàng", "Đã thanh toán", "Đóng gói", "Đang vận chuyển", "Đã giao"; for a cash or unspecified method "Đã thanh toán" comes last and is done at delivery, otherwise it is done once paid; "Đóng gói" is done from the hand-over, the two last journey steps from delivery or completion; the first step not done is current); `Descriptions`
for recipient, phone, address, payment method and voucher; an items `Table`; an amounts `Descriptions`
(subtotal, shipping, discount, total); and `Tabs` ("Hành trình", "Trả hàng / Hoàn tiền") whose active tab is held
in `?tab=` (default `timeline`). Header actions: "Mua lại" (primary), "Yêu cầu trả hàng" (COMPLETED orders)
and "Hủy đơn" (cancellable orders). The cancel flow SHALL call `cancelOrderAction` (it SHALL NOT only set local
state and reload). When the order is CANCELLED the `Stepper` SHALL be replaced by an `Alert` "Đơn hàng đã hủy".

#### Scenario: The detail shows header, progress, descriptions, items and tabs

- **WHEN** a buyer opens the detail of their SHIPPED order
- **THEN** the header shows the breadcrumb, order id, a "shipped" `OrderStatusBadge` and the total; the
  `Stepper` marks "Đang vận chuyển" with `aria-current="step"`; recipient and payment `Descriptions` and the
  items `Table` are visible; and the "Hành trình" tab is active
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `shows header, progress, descriptions, items and tabs for a shipped order`, `apps/buyer/src/features/order/OrderDetailView.test.tsx` `shows the breadcrumb link, the recipient and the payment figures`, `apps/buyer/src/features/order/OrderStatusBadge.test.tsx` `maps order statuses to tones`, `packages/web/contract/src/views/orders.test.ts` `maps amounts, the address and the default currency`

#### Scenario: The active tab is held in the URL

- **WHEN** a buyer selects the "Trả hàng / Hoàn tiền" tab
- **THEN** the URL gains `?tab=returns`, and reloading that URL shows the same tab
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailTabs.test.tsx` `writes the selected tab to ?tab= and drops it for the default`, `apps/buyer/src/app/(shop)/account/orders/[id]/page.test.tsx` `opens the returns tab from ?tab=returns`

#### Scenario: A cancelled order shows an Alert instead of the Stepper

- **WHEN** a buyer opens a CANCELLED order
- **THEN** an `Alert` "Đơn hàng đã hủy" is shown, no `Stepper` is rendered, and "Hủy đơn" is not offered
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `replaces the Stepper by an Alert on a cancelled order`

#### Scenario: Cancelling from the detail really cancels

- **WHEN** a buyer confirms "Hủy đơn" in the detail `Modal`
- **THEN** `cancelOrderAction` is called once with the order id, a success toast shows, and after revalidation
  the header badge reads "Đã hủy"
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderActionButtons.test.tsx` `calls cancelOrderAction once, with a pending state, then closes and toasts`, `apps/buyer/src/features/order/OrderDetailView.test.tsx` `cancel calls cancelOrderAction once and the badge follows the revalidated order`, `contexts/ordering/order/internal/rpc/cancel_reason_test.go` `TestCancelOrderWithoutReasonCode`, `contexts/ordering/order/internal/rpc/cancel_reason_test.go` `TestCancelOrderStoresChosenReason`, `apps/buyer/src/lib/gateway/orders.test.ts` `Order lifecycle: cancel sends the reason code with the label`

#### Scenario: The order steps follow payment and delivery

- **WHEN** a cash order is on the road, a paid order is delivered and not yet completed, and a cash order is delivered
- **THEN** the cash order on the road does not show "Đã thanh toán" as done, and both delivered orders show all five steps done
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `a cash order on the road is not paid`; `apps/buyer/src/features/order/OrderDetailView.test.tsx` `a delivered order is delivered before it is completed`

### Requirement: OrderTimeline renders checkpoints and the saga failure checkpoint

`OrderTimeline` SHALL be built on `Timeline` (vertical). The app SHALL ask `GetTracking` for the parcel to the buyer
only for an order with a tracking number. WHEN there is a parcel the card SHALL show a header with the shipping
brand, the code and the parcel state, and its moves newest first, the first marked current, each with its state
text, its reason text when it has one and its time, without saga steps and without the failure alert. WHEN a
SHIPPED order without delivery has no parcel yet the card SHALL say "Đang chờ tạo kiện"; WHEN the journey cannot
be read it SHALL show a warning "Chưa tải được hành trình". In both cases, and for any other order without a
parcel, the saga steps SHALL follow; `Empty` ("Chưa có thông tin vận chuyển cho đơn hàng này.") SHALL show only
when there is no parcel, no such message and no saga step. In the saga view a step with
status SUCCESS SHALL render as success, PENDING as pending, SKIPPED or an unknown status as neutral, and COMPENSATED as the **failure
checkpoint**: an error item showing the Vietnamese title of the step kind, detail and timestamp with `data-testid="timeline-failure"`,
plus an `Alert type="error"` above the timeline with the recovery action "Mua lại". The existing testids
`order-timeline`, `timeline-checkpoint`, `timeline-saga`, `timeline-saga-step`, `timeline-empty` SHALL be
kept. The component SHALL be server-compatible (no `"use client"`) and be wrapped in `Suspense` with a
`Skeleton` fallback of the same footprint.

#### Scenario: Shipment checkpoints are listed newest first

- **WHEN** an order has a parcel with a pickup and a failed delivery for no answer
- **THEN** one `timeline-checkpoint` item per move is shown, newest first and marked current, with the reason only on the failed delivery, and the brand, code and state in the header
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderTimeline.test.tsx` `lists the moves of the parcel newest first`; `apps/buyer/src/features/order/OrderTimeline.test.tsx` `shows the carrier, the code and the state of the parcel`

#### Scenario: An awaited parcel is said to be awaited

- **WHEN** a SHIPPED order without delivery has a tracking number and no parcel yet, and a cancelled order has none
- **THEN** the first reads "Đang chờ tạo kiện" and the second does not
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderTimeline.test.tsx` `says that the parcel is awaited`; `apps/buyer/src/features/order/OrderTimeline.test.tsx` `awaits a parcel only on an undelivered shipped order`

#### Scenario: A journey that did not load keeps the order steps

- **WHEN** `GetTracking` fails
- **THEN** the warning "Chưa tải được hành trình" shows above the saga steps
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderTimeline.test.tsx` `says that the journey did not load and keeps the order steps`

#### Scenario: No parcel is asked before the hand-over

- **WHEN** the order has no tracking number
- **THEN** `GetTracking` is not called and the saga steps show
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderTimeline.test.tsx` `asks for no parcel before the hand-over`

#### Scenario: A failed saga step is surfaced as the failure checkpoint

- **WHEN** an order has no parcel and its saga steps are order SUCCESS, stock SUCCESS, payment SKIPPED,
  compensation COMPENSATED
- **THEN** the compensated step renders as an error item with
  `data-testid="timeline-failure"` showing its detail, and an error `Alert` with a "Mua lại" action is shown
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderTimeline.test.tsx` `surfaces a failed saga as the failure checkpoint with a recovery action`

#### Scenario: A pending saga step is distinguished from failure

- **WHEN** the saga steps are order SUCCESS and payment PENDING
- **THEN** the payment step renders as pending, no `timeline-failure` item exists, and no error `Alert` is shown
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderTimeline.test.tsx` `shows a pending saga step without a failure item or alert`, `contexts/ordering/order/internal/rpc/saga_view_test.go` `TestSagaView_PendingOrder`

#### Scenario: No tracking information shows Empty

- **WHEN** an order has neither a parcel nor saga steps
- **THEN** `timeline-empty` renders an `Empty` with the configured text
- **VERIFIED BY**: Vitest `apps/buyer/src/features/order/OrderTimeline.test.tsx` › OrderTimeline › shows an empty state when there is neither parcel nor saga. Not verifiable end to end: every order created through the edge has saga steps, so an order with neither a parcel nor saga steps cannot be seeded.

### Requirement: Returns are requested in a Modal with validation and feedback

The returns tab SHALL show the list of `undo-screens`, or an `Empty` ("Chưa có yêu cầu trả hàng hay hoàn tiền") when the list was read and is empty.
The return request form SHALL open in a `Modal` from the button "Yêu cầu trả hàng", with these fields: whether goods come back
(`RadioGroup`, where a return is off while the quote says that it is blocked), the reason (`Select`, required, only the reasons that fit the kind), and a note (required for OTHER). With goods it SHALL list each line of the order with
its product, its variant and a quantity from 0 to what the quote leaves; without goods it SHALL have a refund amount (`Input` number, greater than 0
and at most what the quote leaves).
While a field is missing or wrong, submitting SHALL show an error at each such field, move the focus to the first and call nothing; with a complete form the button SHALL be disabled until its quote is shown, except the unchanged content of a lost answer, which goes with its key. Submitting SHALL call `createReturnRequestAction` with the kind, the reason as `ReturnReason`, the units or the amount, the note and the request key and, while pending, show `isLoading` on the submit
button, disable the fields and prevent dismissing the Modal. Success SHALL close the Modal, show a success
toast and refresh the section from revalidated data; failure SHALL keep the Modal open and show a message in place.
The buyer's section SHALL NOT offer any refund control: refunding is an act of the seller. The testids `return-section`, `return-reason`,
`return-amount` and `return-submit` SHALL be kept, and the list SHALL have `return-lines`; the stage has `undo-badge` and `undo-sentence`.

#### Scenario: Submitting a valid return

- **WHEN** a buyer opens "Yêu cầu trả hàng", chooses a reason and one unit, waits for the quote and submits
- **THEN** the submit button shows a pending state, then the Modal closes, a success toast shows, and the
  section shows the return with the badge "Chờ người bán trả lời"
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestModal.test.tsx` `sends a valid return and closes`

#### Scenario: Validation blocks an invalid form

- **WHEN** a buyer submits without a reason, without a unit, with OTHER without a note, without an amount, and with an amount greater than what the quote leaves
- **THEN** each missing or wrong field has its error, the first has the focus, no action is called, and the Modal stays open
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestModal.test.tsx` `blocks an invalid form with inline errors and calls no action`

#### Scenario: A failed submission keeps the Modal open

- **WHEN** `createReturnRequestAction` returns `{ ok: false, error }`
- **THEN** a message in place shows the error, the Modal stays open and the submit button is enabled again
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestModal.test.tsx` `keeps the Modal open and toasts the error when the action fails`, `contexts/ordering/order/internal/order/return_refund_test.go` `TestCreateReturnRequest_Cap`

#### Scenario: The buyer sees the return status without a refund button

- **WHEN** a buyer opens an order whose return is APPROVED or REFUND_DECIDED
- **THEN** the return section shows the badge of the stage and no refund button; the refund itself is performed by the seller
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `draws every stage for the buyer`

#### Scenario: The return is not offered for non-eligible orders

- **WHEN** a buyer opens a PENDING order
- **THEN** the "Yêu cầu trả hàng" button is not shown
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `offers Mua lại and Hủy đơn but not a return on a pending order`

#### Scenario: Return lines: Every line can be reached and told apart

- **WHEN** an order of 20 lines with two variants of one product, a bundle line and a line of which nothing is left is opened at 375 px and used by keyboard alone
- **THEN** each picker is named by its product and variant, the line without units has none, the bundle line is marked, the button is reached, and axe finds nothing
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestModal.test.tsx` `every line can be reached and told apart`

### Requirement: Other users' and missing orders render Result pages, not data

The detail page SHALL resolve the order with a discriminated result (`ok`, `forbidden`, `not_found`, `error`).
For `forbidden` it SHALL render `Result status="403"` ("Bạn không có quyền xem đơn hàng này") with the action
"Về đơn hàng của tôi" linking to `/account/orders`, and SHALL NOT fetch or render the shipment, saga, items or
any order field. For `not_found` it SHALL render `Result status="404"` with the same recovery action. For
`error` it SHALL render an `Alert` with a retry action. Unauthenticated users SHALL be redirected to `/login`.

#### Scenario: An order of another user shows 403

- **WHEN** buyer A opens `/account/orders/<id>` for an order owned by buyer B
- **THEN** a 403 `Result` is shown with a link to `/account/orders`, and no recipient, item or amount of that
  order appears in the page

#### Scenario: A missing order shows 404

- **WHEN** a buyer opens `/account/orders/does-not-exist`
- **THEN** a 404 `Result` is shown with a link to `/account/orders`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/orders/[id]/page.test.tsx` `renders a 404 Result for a missing order`, `apps/buyer/src/lib/gateway/orders.test.ts` `getOrderResult maps NotFound and an empty response to not_found`

#### Scenario: A transport failure offers retry

- **WHEN** the order request fails with a non-permission, non-not-found error
- **THEN** an `Alert` with a "Thử lại" action is shown, and not a 404
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/orders/[id]/page.test.tsx` `renders an Alert with retry, not a 404, on a transport error`

### Requirement: Order screens never shift layout

Both routes SHALL provide `loading.tsx` with `Skeleton` blocks matching their footprint. Async blocks on the
detail (timeline, returns) SHALL be wrapped in `Suspense` with a same-height `Skeleton`. Item thumbnails SHALL
use `Image` with a fixed 1:1 box and the `getImageUrl()` fallback; images in the first order card or the first
screen are eager, the rest below the fold SHALL be `loading="lazy"`. Pending buttons SHALL preserve their width.

#### Scenario: Thumbnails reserve their box

- **WHEN** order thumbnails load slowly or fail
- **THEN** each keeps a fixed 1:1 box (fallback placeholder on failure) and surrounding text does not move
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderList.test.tsx` `keeps the thumbnail box when an item has no image`, `packages/web/ui/src/adapters/Image.test.tsx` `the box is square before and after a failed load and the fallback shows`

#### Scenario: Below-the-fold images are lazy

- **WHEN** the list shows more than three orders
- **THEN** thumbnails in cards below the first screen carry `loading="lazy"`

#### Scenario: The detail does not jump when the timeline resolves

- **WHEN** the detail renders before shipment and saga data arrive
- **THEN** a `Skeleton` of the timeline's footprint is shown and replaced without moving the sections below it

### Requirement: Order screens follow the type scale, colour and responsive rules

Order screens SHALL use only the 12/14/16/20/24 type scale (no `text-[Npx]` or other arbitrary values) and
design tokens. Brand colour SHALL appear only on primary CTAs, `PriceTag` and badges/counts; statuses SHALL use
semantic tones. At a 375px viewport the page SHALL have no horizontal page scroll, status tabs SHALL scroll
horizontally inside their own container, order rows and the items `Table` SHALL stack, the `Stepper` SHALL be
vertical, header actions SHALL wrap into full-width buttons with the primary action first, and the Modals SHALL
be full width. At 1024px and wider the detail content SHALL be at most 1024px wide (the `max-w-5xl` content
column of the order detail layout), the `Stepper` horizontal, the items shown as table columns and header actions
inline at the right of the header.

#### Scenario: Mobile layout at 375px

- **WHEN** `/account/orders` and a detail page are opened at a 375px wide viewport
- **THEN** `document.documentElement.scrollWidth` does not exceed the viewport width, the tab bar scrolls inside
  its own container, and the action buttons are full width

#### Scenario: Desktop layout at 1280px

- **WHEN** a detail page is opened at 1280px wide
- **THEN** the `Stepper` is horizontal, the items are shown as table columns and the content column is at most
  1024px wide
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/ui_orders_layout.feature` `Mobile layout at 375px`

#### Scenario: No arbitrary type sizes

- **WHEN** the token lint runs over `src/features/order/` and `src/app/account/orders/`
- **THEN** it reports no `text-[..px]`, hex colours or other arbitrary values
- **VERIFIED BY**: `apps/buyer/src/lib/check-tokens.test.ts` `finds no violation in the current source tree`

### Requirement: Server and client boundaries and Server Action contract

Pages, `OrderList`, `OrderTimeline`, the descriptions and items table SHALL be server components. Client code
SHALL be limited to leaf islands: `OrderStatusTabs`, the detail `Tabs`, `OrderActions` (reorder, cancel and
return triggers with their `Modal`s) and `ReviewModal`. `cancelOrderAction`, `reorderAction` and
`createReturnRequestAction` SHALL return `{ ok, error?, data? }` and call `revalidatePath` for `/account/orders` and the
affected `/account/orders/[id]`. Refunds are a seller action (`refundReturnAction` in `features/seller/actions.ts`);
the buyer has no refund control.

#### Scenario: Actions return the standard shape and revalidate

- **WHEN** each of the four actions runs against a mocked gateway for success and for failure
- **THEN** success returns `{ ok: true }` (with `data` where applicable) and calls `revalidatePath`; failure
  returns `{ ok: false, error }` and does not throw
- **VERIFIED BY**: Vitest `apps/buyer/src/features/order/actions.test.ts` › cancelOrderAction › cancels with a reason and revalidates the list and the detail; cancelOrderAction › returns the error shape without throwing or revalidating; reorderAction › returns the item count as data and revalidates; reorderAction › returns the error shape when the gateway throws (and apps/buyer/src/features/order/returns.actions.test.ts › createReturnRequestAction › creates the return request and returns its view; createReturnRequestAction › returns an error shape when the gateway throws). Not verifiable end to end: the scenario itself runs the actions against a mocked gateway, so it is a unit scenario by construction;

#### Scenario: Pages are not client components

- **WHEN** the source of `app/account/orders/page.tsx` and `app/account/orders/[id]/page.tsx` is inspected
- **THEN** neither contains `"use client"`, and the order data is rendered in the server HTML response
- **VERIFIED BY**: `apps/buyer/src/directives.test.ts` `has no use client directive`

### Requirement: Tracking hooks and test hooks are unchanged

The order screens SHALL NOT add, remove or alter tracking hooks (`TrackLink`, `TrackImpression`,
`SearchImpressions`, `AnalyticsProvider`, recommendation placement attribution) or any `data-*` attribute.
All existing `data-testid` values on these components SHALL be preserved, except `return-status`: the stage has `undo-badge` and `undo-sentence`. The impression, click and attribution
events that fire on other routes SHALL still fire after the buyer reorders and lands on `/cart`.

#### Scenario: Test ids and data attributes are preserved

- **WHEN** the component tests for `OrderTimeline`, `UndoSection` and `ReturnRequestModal` are run against the
  rebuilt components
- **THEN** they pass with these selectors (`order-timeline`, `timeline-checkpoint`,
  `timeline-saga`, `timeline-saga-step`, `timeline-empty`, `return-section`, `return-reason`,
  `return-amount`, `return-submit`, `undo-badge`, `undo-sentence`)
- **VERIFIED BY**: `apps/buyer/src/features/order/orderGuards.test.ts` `keeps every existing e2e test id`

#### Scenario: Tracking events still fire after reorder

- **WHEN** a buyer clicks "Mua lại" and lands on `/cart`
- **THEN** the page view event from `AnalyticsProvider` fires and the cart page's existing tracking events are
  emitted exactly as before this change
- **VERIFIED BY**: `apps/buyer/src/features/tracking/AnalyticsProvider.test.tsx` `[Returning consented buyer loads GTM once] a=1 cookie: default then update, 1 script`

### Requirement: The order detail explains the cancel of an unavailable seller's order

The buyer order detail SHALL say in the "Đơn hàng đã hủy" alert that the seller cannot deliver when `cancel_reason` is
`CANCEL_REASON_SELLER_UNAVAILABLE`. It SHALL name no money and no xu, whether or not the order was paid; the stage of the cancel beside it says where they are (`undo-screens`). It SHALL NOT say that the
seller is banned.

#### Scenario: Seller ban: The order detail names a neutral reason
- **WHEN** the buyer opens an order `CANCELLED` with `CANCEL_REASON_SELLER_UNAVAILABLE`, one that was paid and one that was not
- **THEN** both show "Người bán không thể giao đơn hàng này nên hệ thống đã hủy đơn."
- **AND** neither names money
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `Seller ban: the order detail names a neutral reason - seller unavailable cancel`

### Requirement: The order list shows which orders share a checkout

An order row SHALL show the label "Đặt cùng lúc với đơn khác" when another order on the shown page of the list has the same `checkout_id`. An order without a `checkout_id`, or whose checkout has no other order on the page, SHALL have no label.

#### Scenario: Order visibility: Orders of one checkout are labelled
- **WHEN** the list shows two orders of one checkout, one order of another checkout and two orders without a checkout id
- **THEN** the two orders of the shared checkout show the label and the other three do not
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderList.test.tsx` `labels the orders that share a checkout and no other order`

### Requirement: The order detail explains a cancel by delivery

The detail of a CANCELLED order SHALL explain it with `buyerCancelNote` of the web contract: stock is said to be back only where that is true. The note SHALL name no money and no xu; the stage of the cancel beside it says where they are (`undo-screens`). The pay page of a cancelled order SHALL show the same note and lead to the detail of the order.

#### Scenario: A lost parcel does not say that stock went back

- **WHEN** the detail is rendered for an order cancelled because its parcel was lost
- **THEN** it shows the words of a lost parcel and nothing about stock
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `a lost parcel does not say that stock went back`

#### Scenario: The pay page of a cancelled order leads to its money

- **WHEN** the buyer opens the pay page of a paid order that was cancelled because its parcel was lost
- **THEN** it shows the words of a lost parcel without an amount and without a promise, and its link opens `/account/orders/{id}`
- **VERIFIED BY**: `apps/buyer/src/app/(checkout)/checkout/pay/[id]/page.test.tsx` `a cancelled order leads to its money`
