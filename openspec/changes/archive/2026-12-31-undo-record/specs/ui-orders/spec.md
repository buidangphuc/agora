## MODIFIED Requirements

### Requirement: OrderStatusBadge is the single status presentation

`OrderStatusBadge` SHALL be a `Tag`-based component used wherever an order or return status is shown
(list rows, detail header, return section). It SHALL map `OrderStatus` (PENDING, PAID, SHIPPED, COMPLETED,
CANCELLED) and `ReturnStatus` (PENDING, APPROVED, REJECTED, REFUND_DECIDED) to semantic tones from design tokens
(warning, info, success, danger, neutral), render the status text, use no emoji, no arbitrary font sizes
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

### Requirement: Returns are requested in a Modal with validation and feedback

`ReturnRequestSection` SHALL show the existing return as `Descriptions` (reason, refund amount) with an
`OrderStatusBadge`, or an `Empty` ("Chưa có yêu cầu trả hàng") when none exists. The return request form SHALL
open in a `Modal` from the header button "Yêu cầu trả hàng", with `FormItem` fields: reason (`Select`,
required) and refund amount (`Input` number, greater than 0 and at most the order total, default the order
total). Submitting SHALL call `createReturnRequestAction` with the reason as text and as `ReturnReason` and, while pending, show `isLoading` on the submit
button, disable the fields and prevent dismissing the Modal. Success SHALL close the Modal, show a success
toast and refresh the section from revalidated data; failure SHALL keep the Modal open and show an error toast.
The buyer's return section SHALL NOT offer any refund control: refunding is a seller action (the seller
order page's returns tab, "Hoàn tiền" with a confirm `Modal`, `data-testid="return-refund"` in `SellerReturns`),
so the buyer only sees the resulting return status. The existing
testids `return-section`, `return-reason`, `return-amount`, `return-submit`, `return-status` SHALL be kept.

#### Scenario: Submitting a valid return

- **WHEN** a buyer opens "Yêu cầu trả hàng", chooses a reason, keeps the default amount and submits
- **THEN** the submit button shows a pending state, then the Modal closes, a success toast shows, and the
  section shows the return with a "pending" `OrderStatusBadge`

#### Scenario: Validation blocks an invalid form

- **WHEN** a buyer submits with no reason, or with an amount greater than the order total
- **THEN** the corresponding `FormItem` shows an inline error, no action is called, and the Modal stays open
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestSection.test.tsx` `blocks an invalid form with inline errors and calls no action`

#### Scenario: A failed submission keeps the Modal open

- **WHEN** `createReturnRequestAction` returns `{ ok: false, error }`
- **THEN** an error toast shows the error, the Modal stays open and the submit button is enabled again
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestSection.test.tsx` `keeps the Modal open and toasts the error when the action fails`, `contexts/ordering/order/internal/order/return_refund_test.go` `TestCreateReturnRequest_Cap`

#### Scenario: The buyer sees the return status without a refund button

- **WHEN** a buyer opens an order whose return is APPROVED or REFUND_DECIDED
- **THEN** the return section shows the matching `OrderStatusBadge` and no refund button
  (`return-refund` is absent); the refund itself is performed by the seller

#### Scenario: The return is not offered for non-eligible orders

- **WHEN** a buyer opens a PENDING order
- **THEN** the "Yêu cầu trả hàng" button is not shown
- **VERIFIED BY**: `apps/buyer/src/features/order/OrderDetailView.test.tsx` `offers Mua lại and Hủy đơn but not a return on a pending order`
