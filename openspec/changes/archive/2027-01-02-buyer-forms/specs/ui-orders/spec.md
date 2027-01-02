## MODIFIED Requirements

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
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderActionButtons.test.tsx` `calls cancelOrderAction once, with a pending state, then closes and toasts`, `apps/buyer/src/features/order/OrderDetailView.test.tsx` `cancel calls cancelOrderAction once and the badge follows the revalidated order`, `contexts/ordering/order/internal/rpc/cancel_reason_test.go` `TestCancelOrderWithoutReasonCode`, `contexts/ordering/order/internal/rpc/cancel_reason_test.go` `TestCancelOrderStoresChosenReason`, `apps/buyer/src/lib/gateway/orders.test.ts` `Order lifecycle: cancel sends the reason code and no label`

#### Scenario: The order steps follow payment and delivery

- **WHEN** a cash order is on the road, a paid order is delivered and not yet completed, and a cash order is delivered
- **THEN** the cash order on the road does not show "Đã thanh toán" as done, and both delivered orders show all five steps done
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `a cash order on the road is not paid`; `apps/buyer/src/features/order/OrderDetailView.test.tsx` `a delivered order is delivered before it is completed`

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
