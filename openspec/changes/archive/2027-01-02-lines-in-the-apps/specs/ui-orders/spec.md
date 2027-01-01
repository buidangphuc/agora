## MODIFIED Requirements

### Requirement: Returns are requested in a Modal with validation and feedback

The returns tab SHALL show the list of `undo-screens`, or an `Empty` ("Chưa có yêu cầu trả hàng hay hoàn tiền") when the list was read and is empty.
The return request form SHALL open in a `Modal` from the button "Yêu cầu trả hàng", with these fields: whether goods come back
(`RadioGroup`, where a return is off while the quote says that it is blocked), the reason (`Select`, required, only the reasons that fit the kind), and a note (required for OTHER). With goods it SHALL list each line of the order with
its product, its variant and a quantity from 0 to what the quote leaves; without goods it SHALL have a refund amount (`Input` number, greater than 0
and at most what the quote leaves).
While a field is missing or wrong, submitting SHALL show an error at each such field, move the focus to the first and call nothing; with a complete form the button SHALL be disabled until its quote is shown, except the unchanged content of a lost answer, which goes with its key. Submitting SHALL call `createReturnRequestAction` with the kind, the reason as `ReturnReason`, the units or the amount, the note and the request key and, while pending, show `isLoading` on the submit
button, disable the fields and prevent dismissing the Modal. Success SHALL close the Modal, show a success
toast and refresh the section from revalidated data; failure SHALL keep the Modal open and show an error toast.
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

#### Scenario: Return lines: Every line can be reached and told apart

- **WHEN** an order of 20 lines with two variants of one product, a bundle line and a line of which nothing is left is opened at 375 px and used by keyboard alone
- **THEN** each picker is named by its product and variant, the line without units has none, the bundle line is marked, the button is reached, and axe finds nothing
- **VERIFIED BY**: `apps/buyer/src/features/order/ReturnRequestModal.test.tsx` `every line can be reached and told apart`
