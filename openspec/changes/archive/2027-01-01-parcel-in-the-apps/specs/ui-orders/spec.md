## ADDED Requirements

### Requirement: The order detail explains a cancel by delivery

The detail of a CANCELLED order SHALL explain it with `buyerCancelNote` of the web contract: stock is said to be back only where that is true, and money or xu are named only when the order had them.

#### Scenario: A lost parcel does not say that stock went back

- **WHEN** the detail is rendered for an order cancelled because its parcel was lost
- **THEN** it shows the words of a lost parcel and nothing about stock
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `a lost parcel does not say that stock went back`

## MODIFIED Requirements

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

`OrderStatusBadge` SHALL be a `Tag`-based component used wherever an order or return status is shown
(list rows, detail header, return section). It SHALL map `OrderStatus` (PENDING, PAID, SHIPPED, COMPLETED,
CANCELLED) and `ReturnStatus` (PENDING, APPROVED, REJECTED, REFUND_DECIDED) to semantic tones from design tokens
(warning, info, success, danger, neutral), render the status text (for an order the text of `orderStateText`, which reads "Đã giao" for a SHIPPED order with a delivery time, with the tone of the status), use no emoji, no arbitrary font sizes
(12px), and not use the brand colour. An unknown status SHALL render a neutral tag with its text.

#### Scenario: Statuses map to tones

- **WHEN** `OrderStatusBadge` is rendered for PENDING, SHIPPED, COMPLETED and CANCELLED orders
- **THEN** it renders warning, info, success and neutral tones respectively with the given label text
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderStatusBadge.test.tsx` `maps order statuses to tones`

#### Scenario: Return statuses use the same component

- **WHEN** the return section shows a REFUND_DECIDED return and a REJECTED return
- **THEN** both use `OrderStatusBadge` with success and danger tones, and `data-testid="return-status"` is kept
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderStatusBadge.test.tsx` `maps return statuses to tones`, `apps/buyer/src/features/order/ReturnRequestSection.test.tsx` `lists every return of the order`

#### Scenario: An unknown status does not break the row

- **WHEN** an order arrives with an unrecognised status
- **THEN** a neutral badge with its `statusText` is rendered and the page does not throw
- **VERIFIED BY**: Vitest `apps/buyer/src/features/order/OrderStatusBadge.test.tsx` › OrderStatusBadge › renders an unknown status as a neutral tag with its text. Not verifiable end to end: the gateway never returns an unrecognised order status, so the state cannot be seeded through the edge.

#### Scenario: Return endings: A return settled outside has its own badge

- **WHEN** `OrderStatusBadge` is rendered for a REFUND_DECIDED return in the buyer app and in the seller app
- **THEN** it shows the success tone with the text `Đã chấp nhận hoàn tiền`, not the neutral tag of an unknown status
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderStatusBadge.test.tsx` `maps return statuses to tones`, `apps/seller/src/features/order/OrderStatusBadge.test.tsx` `maps return statuses to tones`

#### Scenario: A delivered order reads Đã giao

- **WHEN** the list and the detail show a SHIPPED order with a delivery time and one without
- **THEN** the badge of the first reads "Đã giao" and of the second "Đang giao hàng"
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderList.test.tsx` `the badge reads Đã giao after delivery`; `apps/buyer/src/features/order/OrderDetailView.test.tsx` `the badge reads Đã giao after delivery`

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
