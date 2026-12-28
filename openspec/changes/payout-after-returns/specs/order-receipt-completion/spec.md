## ADDED Requirements

### Requirement: An order says once when it can no longer be returned

The lifecycle sweep SHALL write one `OrderReturnsClosed` to the outbox and set `orders.returns_closed_at` in one transaction for each order that is COMPLETED, whose `return_window_ends_at` has passed and that has no open return. A return SHALL be open while it is PENDING; while it is APPROVED and the order was paid online, or was not and still has a platform share that is not valued; and for 7 days after it was REJECTED. The sweep SHALL lock the order and then read the returns in a second statement. Orders that were completed before this change SHALL be handled the same way. The event key SHALL be the order id and the event id `order-returns-closed:<order id>`.

#### Scenario: Returns closed: Which orders
- **WHEN** the sweep runs over orders that are paid, shipped, completed in their window, and completed after it with a return that is pending, approved online, rejected yesterday, rejected 8 days ago, refunded, or approved in cash and valued
- **THEN** only the last three and the ones without a return get the event
- **VERIFIED BY**: `contexts/ordering/order/internal/order/returns_closed_test.go` `TestTheSweepClosesOnlyOrdersWithoutAnOpenReturn`

#### Scenario: Returns closed: Once
- **WHEN** the sweep runs twice and on two replicas at the same time
- **THEN** each order has exactly one event
- **VERIFIED BY**: `contexts/ordering/order/internal/store/returns_closed_pg_test.go` `TestAnOrderIsClosedOnce`

#### Scenario: Returns closed: A request at the same moment
- **WHEN** 20 return requests and the sweep run at the same time on orders at the end of their window
- **THEN** no order has both an open return and the event
- **VERIFIED BY**: `contexts/ordering/order/internal/store/returns_closed_pg_test.go` `TestAReturnAndTheSweepNeverBothWin`

#### Scenario: Returns closed: An index serves the sweep
- **WHEN** the query of the sweep is explained with 10000 closed orders
- **THEN** it uses `orders_returns_unclosed_idx`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/returns_closed_pg_test.go` `TestTheSweepUsesItsIndex`

## MODIFIED Requirements

### Requirement: Returns are accepted only inside the return window

`CreateReturnRequest` SHALL accept a return only when the order is SHIPPED, or COMPLETED with now before `return_window_ends_at`. An order in PENDING, PAID or CANCELLED SHALL get `FAILED_PRECONDITION` ("order cannot be returned in its current status"). A COMPLETED order at or after `return_window_ends_at` SHALL get `FAILED_PRECONDITION` with the message "return window closed". The store SHALL check status, window and the mark of `OrderReturnsClosed` again under the lock of the order; an order with the mark SHALL be refused with "return window closed". One window applies to every category. The cap rules (`CreateReturnCapped`: refund amount within the order total minus the non-rejected returns) and buyer ownership SHALL stay as they are. A created return SHALL write one `ReturnRequested` outbox row in the same transaction as the insert, keyed by the order id, with the event id `return-requested:<return id>`, carrying the return id, order id, buyer id, seller id, the stored `refund_amount`, currency and creation time. A refused request SHALL write no row.

#### Scenario: Order receipt: Return on a shipped order is accepted and announced
- **WHEN** the buyer creates a return of 200000 on their SHIPPED order
- **THEN** the return reads PENDING and `order.events` carries exactly one `ReturnRequested` for it with the buyer, the seller and `refund_amount` 200000
- **VERIFIED BY**: `contexts/ordering/order/internal/events/envelope_test.go` `TestBuildReturnRequestedOutboxRow`; `contexts/ordering/order/internal/order/return_window_test.go` `TestCreateReturnOnShippedOrderAcceptedAndAnnounced`

#### Scenario: Order receipt: Return inside the window after completion is accepted
- **WHEN** the buyer creates a return on a COMPLETED order before its `return_window_ends_at`
- **THEN** the return is created PENDING
- **VERIFIED BY**: `contexts/ordering/order/internal/order/return_window_test.go` `TestCreateReturnInsideWindowAfterCompletionAccepted`

#### Scenario: Order receipt: Return after the window closes is refused
- **WHEN** the buyer creates a return on a COMPLETED order after its `return_window_ends_at`
- **THEN** the call fails with `FAILED_PRECONDITION` and the message "return window closed", no return exists and no `ReturnRequested` is written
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
- **THEN** the call fails with `PERMISSION_DENIED` and no `ReturnRequested` is written
- **VERIFIED BY**: `order` `internal/order` `TestCreateReturnOtherBuyerDenied`

#### Scenario: Order receipt: Return above the cap is still refused
- **WHEN** the buyer creates a return whose amount exceeds the order total minus the non-rejected returns
- **THEN** the call fails with `INVALID_ARGUMENT` and no `ReturnRequested` is written
- **VERIFIED BY**: `order` `internal/order` `TestCreateReturnCapStillEnforced`
