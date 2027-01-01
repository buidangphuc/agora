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

## REMOVED Requirements

### Requirement: The order detail shows the money that goes back

**Reason**: It lists the transfers of `payment` beside the returns of `order`, with other words, and only for orders paid online.

**Migration**: `undo-screens` "One list shows everything that takes back an order". A transfer that failed reads as slower than expected (MONEY_STUCK), one that arrived as arrived.
