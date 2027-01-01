## MODIFIED Requirements

### Requirement: Returns are accepted only inside the return window

`CreateReturnRequest` SHALL accept a return only when the order is delivered and is SHIPPED, or COMPLETED with now before `return_window_ends_at`. An order that is SHIPPED or COMPLETED without a delivery SHALL get `FAILED_PRECONDITION` with the reason `ORDER_NOT_DELIVERED`. An order in PENDING, PAID or CANCELLED SHALL get `FAILED_PRECONDITION` ("order cannot be returned in its current status"). A COMPLETED order at or after `return_window_ends_at` SHALL get `FAILED_PRECONDITION` with the message "return window closed". The store SHALL check status, window and the mark of `OrderReturnsClosed` again under the lock of the order; an order with the mark SHALL be refused with "return window closed". One window applies to every category. The rules for units and amounts are those of `undo-record` and `return-refund-settlement`. A repeat of a stored request SHALL be answered with its claim whatever the status and the window are by then. A created return SHALL write one `ReturnChanged` outbox row with the status PENDING in the same transaction as the insert, keyed by the order id, with the event id `return-changed:<return id>:pending`, carrying the return id, order id, buyer id, seller id, the stored amounts, the returned lines, the reason code and the creation time. A refused request SHALL write no row.

#### Scenario: Order receipt: Return on a shipped order is accepted and announced
- **WHEN** the buyer creates a return of one unit worth 200000 on their delivered SHIPPED order
- **THEN** the return reads PENDING and `order.events` carries exactly one `ReturnChanged` with the status PENDING for it with the buyer, the seller, the line and `refund_amount` 200000
- **VERIFIED BY**: `contexts/ordering/order/internal/events/return_changed_test.go` `TestBuildReturnChangedOutboxRow`; `contexts/ordering/order/internal/order/return_window_test.go` `TestCreateReturnOnShippedOrderAcceptedAndAnnounced`

#### Scenario: Order receipt: Return inside the window after completion is accepted
- **WHEN** the buyer creates a return on a COMPLETED order before its `return_window_ends_at`
- **THEN** the return is created PENDING
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_window_test.go` `TestCreateReturnInsideWindowAfterCompletionAccepted`

#### Scenario: Order receipt: Return after the window closes is refused
- **WHEN** the buyer creates a return on a COMPLETED order after its `return_window_ends_at`
- **THEN** the call fails with `FAILED_PRECONDITION` and the message "return window closed", no return exists and no `ReturnChanged` is written
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_window_test.go` `TestCreateReturnRequestWindowClosedIsFailedPrecondition`

#### Scenario: Order receipt: Return at the exact window end is refused
- **WHEN** a return is created at the instant equal to `return_window_ends_at`
- **THEN** the call fails with "return window closed"
- **VERIFIED BY**: `order` `internal/order` `TestCreateReturnAtWindowEndRefused`

#### Scenario: Order receipt: Return on a paid unshipped order is refused
- **WHEN** the buyer creates a return on their PAID order
- **THEN** the call fails with `FAILED_PRECONDITION` and no return exists
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_window_test.go` `TestCreateReturnOnPaidUnshippedRefused`

#### Scenario: Order receipt: Return on a pending or cancelled order is refused
- **WHEN** the buyer creates a return on their PENDING order, then on a CANCELLED order
- **THEN** each call fails with `FAILED_PRECONDITION`
- **VERIFIED BY**: `order` `internal/order` `TestCreateReturnPendingOrCancelledRefused`

#### Scenario: Order receipt: Another buyer cannot return the order
- **WHEN** a buyer who does not own the order creates a return on it
- **THEN** the call fails with `PERMISSION_DENIED` and no `ReturnChanged` is written
- **VERIFIED BY**: `order` `internal/order` `TestCreateReturnOtherBuyerDenied`

#### Scenario: Order receipt: Return above the cap is still refused
- **WHEN** the buyer creates a return whose amount exceeds the order total minus the non-rejected returns
- **THEN** the call fails with `INVALID_ARGUMENT` and no `ReturnChanged` is written
- **VERIFIED BY**: `order` `internal/order` `TestCreateReturnCapStillEnforced`

#### Scenario: Order receipt: A return needs a delivery

- **WHEN** the buyer asks for a return of a shipped order before its delivery, then after it
- **THEN** the first request is refused as not delivered and the second is accepted
- **VERIFIED BY**: `contexts/ordering/order/internal/order` `TestAReturnNeedsADelivery`
