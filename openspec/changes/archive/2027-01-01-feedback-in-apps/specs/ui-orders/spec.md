## MODIFIED Requirements

### Requirement: Returns are requested in a Modal with validation and feedback

The returns tab SHALL show the list of `undo-screens`, or an `Empty` ("Chưa có yêu cầu trả hàng hay hoàn tiền") when the list was read and is empty.
The return request form SHALL open in a `Modal` from the button "Yêu cầu trả hàng", with `FormItem` fields: reason (`Select`,
required) and refund amount (`Input` number, greater than 0 and at most what the quote leaves, default all of it).
Submitting SHALL call `createReturnRequestAction` with the reason as text and as `ReturnReason` and, while pending, show `isLoading` on the submit
button, disable the fields and prevent dismissing the Modal. Success SHALL close the Modal, show a success
toast and refresh the section from revalidated data; failure SHALL keep the Modal open and show an error toast.
The buyer's section SHALL NOT offer any refund control: refunding is an act of the seller. The testids `return-section`, `return-reason`,
`return-amount` and `return-submit` SHALL be kept; the stage has `undo-badge` and `undo-sentence`.

#### Scenario: Submitting a valid return

- **WHEN** a buyer opens "Yêu cầu trả hàng", chooses a reason, keeps the default amount and submits
- **THEN** the submit button shows a pending state, then the Modal closes, a success toast shows, and the
  section shows the return with the badge "Chờ người bán trả lời"
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestModal.test.tsx` `sends a valid return and closes`

#### Scenario: Validation blocks an invalid form

- **WHEN** a buyer submits with no reason, or with an amount greater than what the quote leaves
- **THEN** the corresponding `FormItem` shows an inline error, no action is called, and the Modal stays open
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestModal.test.tsx` `blocks an invalid form with inline errors and calls no action`

#### Scenario: A failed submission keeps the Modal open

- **WHEN** `createReturnRequestAction` returns `{ ok: false, error }`
- **THEN** an error toast shows the error, the Modal stays open and the submit button is enabled again
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestModal.test.tsx` `keeps the Modal open and toasts the error when the action fails`, `contexts/ordering/order/internal/order/return_refund_test.go` `TestCreateReturnRequest_Cap`

#### Scenario: The buyer sees the return status without a refund button

- **WHEN** a buyer opens an order whose return is APPROVED or REFUND_DECIDED
- **THEN** the return section shows the badge of the stage and no refund button; the refund itself is performed by the seller
- **VERIFIED BY**: `apps/buyer/src/features/order/UndoSection.test.tsx` `draws every stage for the buyer`

#### Scenario: The return is not offered for non-eligible orders

- **WHEN** a buyer opens a PENDING order
- **THEN** the "Yêu cầu trả hàng" button is not shown
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `offers Mua lại and Hủy đơn but not a return on a pending order`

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
- **THEN** a neutral badge with its `statusText` is rendered and the page does not throw
- **VERIFIED BY**: Vitest `apps/buyer/src/features/order/OrderStatusBadge.test.tsx` › OrderStatusBadge › renders an unknown status as a neutral tag with its text. Not verifiable end to end: the gateway never returns an unrecognised order status, so the state cannot be seeded through the edge.

#### Scenario: Return endings: A return settled outside has its own badge

- **WHEN** `UndoCard` is rendered for the buyer and for the seller for a cash refund that the buyer confirmed
- **THEN** its badge shows the success tone with the text `Đã xong`, not the neutral tag of an unknown stage
- **VERIFIED BY**: `packages/web/ui/src/adapters/UndoCard.test.tsx` `tones the badge of every stage`

#### Scenario: A delivered order reads Đã giao

- **WHEN** the list and the detail show a SHIPPED order with a delivery time and one without
- **THEN** the badge of the first reads "Đã giao" and of the second "Đang giao hàng"
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderList.test.tsx` `the badge reads Đã giao after delivery`; `apps/buyer/src/features/order/OrderDetailView.test.tsx` `the badge reads Đã giao after delivery`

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

### Requirement: The order detail explains the cancel of an unavailable seller's order

The buyer order detail SHALL say in the "Đơn hàng đã hủy" alert that the seller cannot deliver when `cancel_reason` is
`CANCEL_REASON_SELLER_UNAVAILABLE`. It SHALL name no money and no xu, whether or not the order was paid; the stage of the cancel beside it says where they are (`undo-screens`). It SHALL NOT say that the
seller is banned.

#### Scenario: Seller ban: The order detail names a neutral reason
- **WHEN** the buyer opens an order `CANCELLED` with `CANCEL_REASON_SELLER_UNAVAILABLE`, one that was paid and one that was not
- **THEN** both show "Người bán không thể giao đơn hàng này nên hệ thống đã hủy đơn."
- **AND** neither names money
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `Seller ban: the order detail names a neutral reason - seller unavailable cancel`

## REMOVED Requirements

### Requirement: The order detail shows the money that goes back

**Reason**: It lists the transfers of `payment` beside the returns of `order`, with other words, and only for orders paid online.

**Migration**: `undo-screens` "One list shows everything that takes back an order". A transfer that failed reads as slower than expected (MONEY_STUCK), one that arrived as arrived.
