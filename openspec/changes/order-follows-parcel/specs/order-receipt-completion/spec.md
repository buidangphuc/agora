## ADDED Requirements

### Requirement: A delivered order completes by itself after the auto-complete window

When an order moves to SHIPPED, `order` SHALL set `shipped_at` to that time and leave `auto_complete_at` unset. When the delivery of the parcel is marked, `order` SHALL set `delivered_at` once and `auto_complete_at` to the later of the delivery and now, plus `AUTO_COMPLETE_AFTER` (default 168 hours). A SHIPPED order without a delivery SHALL NOT be completed. The lifecycle sweep SHALL move every SHIPPED order whose `auto_complete_at` is at or before now to COMPLETED by compare-and-set with actor system and `completed_by` SYSTEM, handling at most 100 orders per run, oldest `auto_complete_at` first. The sweep SHALL skip an order that has a return in status PENDING, or in status APPROVED when the order has a paid time (paid online), and SHALL complete it on the first run after no such return remains. An APPROVED return on a cash-on-delivery order (no paid time) SHALL NOT block the sweep. An order not yet at its `auto_complete_at` SHALL NOT be completed by the sweep. Every move to COMPLETED (buyer or system) SHALL clear `auto_complete_at` in the same compare-and-set, so `auto_complete_at` is unset on an order that is not SHIPPED.

#### Scenario: Order receipt: The delivery stamps the auto-complete deadline

- **WHEN** the seller ships an order and its parcel is delivered
- **THEN** the order has no `auto_complete_at` before the delivery and the configured window from it afterwards
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/confirm_receipt_test.go` `TestGetOrder_LifecycleDeadlinesOnTheWire`

#### Scenario: Order receipt: Unconfirmed shipped order completes after the window
- **WHEN** a SHIPPED order passes its `auto_complete_at` with no confirm and the sweep runs
- **THEN** the order reads COMPLETED with `completed_at` set and no `auto_complete_at`, and `order.events` carries exactly one `OrderCompleted` for it with `completed_by` SYSTEM
- **VERIFIED BY**: `contexts/ordering/order/internal/order/sweep_receipt_test.go` `TestSweepCompletesUnconfirmedShippedOrder`; `contexts/ordering/order/internal/order/sweep_receipt_test.go` `TestSweepAutoCompleteIdempotent`; `contexts/ordering/order/internal/app/auto_complete_window_test.go` `TestRunSweepCompletesAShippedOrderLeftPastTheConfiguredWindow`

#### Scenario: Order receipt: A shipped order inside its window is not completed
- **WHEN** the sweep runs while a SHIPPED order's `auto_complete_at` is still in the future
- **THEN** the order stays SHIPPED and no `OrderCompleted` exists for it
- **VERIFIED BY**: `order` `internal/order` `TestSweepDoesNotCompleteBeforeDeadline`

#### Scenario: Order receipt: An open return blocks auto-complete
- **WHEN** a SHIPPED order past its `auto_complete_at` has a return in PENDING, and the sweep runs
- **THEN** the order stays SHIPPED, and it moves to COMPLETED only on the first run after that return is REJECTED
- **VERIFIED BY**: `contexts/ordering/order/internal/order/sweep_receipt_test.go` `TestSweepSkipsOrderWithOpenReturn`, `contexts/ordering/order/internal/store/sweep_queries_pg_test.go` `TestSweepQueries_Postgres`

#### Scenario: Order receipt: An approved unrefunded return blocks auto-complete
- **WHEN** a SHIPPED order that was paid online, past its `auto_complete_at`, has a return in APPROVED, and the sweep runs
- **THEN** the order stays SHIPPED, and it moves to COMPLETED on the first run after that return is REFUND_DECIDED
- **VERIFIED BY**: `order` `internal/order` `TestSweepSkipsOrderWithApprovedReturn`

#### Scenario: Order receipt: An approved return on a cash-on-delivery order does not block auto-complete
- **WHEN** a SHIPPED cash-on-delivery order (no paid time) past its `auto_complete_at` has a return in APPROVED, and the sweep runs
- **THEN** the order moves to COMPLETED with `completed_by` SYSTEM and the return still reads APPROVED
- **VERIFIED BY**: `order` `internal/order` `TestSweepCompletesCODOrderWithApprovedReturn`

#### Scenario: Order receipt: Completion clears the auto-complete deadline

- **WHEN** a delivered SHIPPED order is completed
- **THEN** the stored order has `completed_at` set and `auto_complete_at` NULL, and the sweep never selects it
- **VERIFIED BY**: `order` `internal/store` `TestCompletionClearsAutoCompleteAt`

#### Scenario: Order receipt: A rejected return does not block auto-complete
- **WHEN** a SHIPPED order past its `auto_complete_at` has only a REJECTED return, and the sweep runs
- **THEN** the order moves to COMPLETED
- **VERIFIED BY**: `order` `internal/order` `TestSweepCompletesOrderWithRejectedReturn`

#### Scenario: Order receipt: Confirm racing the sweep completes once
- **WHEN** the buyer confirms receipt of a SHIPPED order at the same moment the sweep completes it
- **THEN** exactly one call wins, the loser gets `FAILED_PRECONDITION` or skips the row, and exactly one `OrderCompleted` is written for the order
- **VERIFIED BY**: `order` `internal/order` `TestConfirmReceiptRacesSweepOneCompletion`

#### Scenario: Order receipt: The sweep handles at most one batch per run
- **WHEN** 250 SHIPPED orders are past their `auto_complete_at` and the sweep runs once
- **THEN** exactly 100 orders become COMPLETED, oldest deadline first, and the remaining 150 are completed by the next two runs
- **VERIFIED BY**: `order` `internal/order` `TestSweepAutoCompleteBatchBound`

#### Scenario: Order receipt: A repeated sweep changes nothing
- **WHEN** the sweep runs twice with no new deadlines in between
- **THEN** the second run completes no order and writes no outbox row
- **VERIFIED BY**: `order` `internal/order` `TestSweepAutoCompleteIdempotent`

#### Scenario: Order follows parcel: A delivered order shows its delivery and completes by the timer

- **WHEN** the sweep runs while a shipped order is on the road, then after its delivery inside and past the window
- **THEN** the order stays SHIPPED on the road and inside the window, and reads COMPLETED past it
- **VERIFIED BY**: `contexts/ordering/order/internal/order` `TestAnOrderOnTheRoadNeverCompletes`; `e2e/tests/e2e/features/order/order_follows_parcel.feature` `Order follows parcel: A delivered order shows its delivery and completes by the timer`

### Requirement: A completion by the buyer or the system emits one OrderCompleted fact

Every move of an order to COMPLETED, by the buyer or the system, SHALL write one `OrderCompleted` row to `order.events` through the outbox in the same transaction as the status change, keyed by the order id, with the event id `order-completed:<order id>`. It SHALL carry the order id, buyer id, seller id, `total_amount`, currency, `completed_by` (BUYER or SYSTEM; old events may hold SELLER), `completed_at`, `return_window_ends_at` and `paid_online` (true when the order has a paid time). A refused or lost transition SHALL write no `OrderCompleted`. If the outbox row cannot be written the status change SHALL roll back.

#### Scenario: Order receipt: Buyer confirm emits OrderCompleted with completed_by BUYER
- **WHEN** the buyer confirms receipt of a SHIPPED order that was paid online
- **THEN** `order.events` carries exactly one `OrderCompleted` for the order with `completed_by` BUYER, `paid_online` true, and the order's `total_amount`, `completed_at` and `return_window_ends_at`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/confirm_receipt_test.go` `TestConfirmReceiptBuyerConfirmsShippedOrder`; `contexts/ordering/order/internal/order/confirm_receipt_test.go` `TestConfirmReceipt_BuyerConfirmsShippedOrder`; `contexts/ordering/order/internal/events/envelope_test.go` `TestCompletedEnvelopeMatchesContract`

#### Scenario: Order receipt: A seller completion is refused and emits nothing

- **WHEN** the seller moves their SHIPPED order to COMPLETED through `UpdateOrderStatus`
- **THEN** the call is refused and `order.events` carries no `OrderCompleted` for it
- **VERIFIED BY**: `contexts/ordering/order/internal/order/confirm_receipt_test.go` `TestUpdateOrderStatus_SellerCompletionEmitsSellerOrderCompleted`

#### Scenario: Order receipt: A cash-on-delivery completion is marked not paid online
- **WHEN** the buyer confirms receipt of a SHIPPED cash-on-delivery order
- **THEN** its `OrderCompleted` carries `paid_online` false
- **VERIFIED BY**: `order` `internal/store` `TestOrderCompletedPaidOnlineFalseForCOD`

#### Scenario: Order receipt: A refused completion emits nothing
- **WHEN** a non-buyer confirm, a confirm of a PAID order, and a seller move of a PAID order to COMPLETED are each refused
- **THEN** `order.events` carries no `OrderCompleted` for that order
- **VERIFIED BY**: `contexts/ordering/order/internal/order/confirm_receipt_test.go` `TestUpdateOrderStatus_RefusedSellerCompletionEmitsNothing`

#### Scenario: Order receipt: Concurrent confirms emit one OrderCompleted
- **WHEN** the buyer sends 8 concurrent `ConfirmReceipt` calls for one SHIPPED order
- **THEN** exactly one succeeds, the other seven fail with `FAILED_PRECONDITION`, and `order.events` carries exactly one `OrderCompleted` for the order
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/confirm_receipt_test.go` `TestConfirmReceiptConcurrentConfirmsEmitOneOrderCompleted`

#### Scenario: Order receipt: Outbox failure rolls the completion back
- **WHEN** the outbox insert fails while an order moves to COMPLETED
- **THEN** the order stays SHIPPED and the caller gets an error
- **VERIFIED BY**: `order` `internal/store` `TestCompletionRollsBackWhenOutboxFails`

## MODIFIED Requirements

### Requirement: The buyer confirms receipt of a shipped order

`OrderService.ConfirmReceipt` SHALL move an order from SHIPPED to COMPLETED by compare-and-set with `completed_by` BUYER, only once `delivered_at` is set and only when the caller's principal id equals the order's `buyer_id`. It SHALL set `completed_at` to the transition time and `return_window_ends_at` to `completed_at` plus `RETURN_WINDOW` (default 15 days), SHALL clear `auto_complete_at`, and SHALL return the updated order. A return of the order in PENDING or APPROVED SHALL NOT block the buyer's confirm. A caller who is not the buyer (the seller, an admin, another buyer, a service) SHALL get `PERMISSION_DENIED` before the order's status is revealed. An order in any status other than SHIPPED, or one that lost the compare-and-set, SHALL get `FAILED_PRECONDITION` and stay unchanged. A SHIPPED order without a delivery SHALL get `FAILED_PRECONDITION` with the reason `ORDER_NOT_DELIVERED`. An unknown order id SHALL get `NOT_FOUND`.

#### Scenario: Order receipt: Buyer confirms a shipped order
- **WHEN** the buyer calls `ConfirmReceipt` on their delivered SHIPPED order
- **THEN** the order reads COMPLETED through the gateway with `completed_at` set, `return_window_ends_at` equal to `completed_at` plus the configured window, and no `auto_complete_at`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/confirm_receipt_test.go` `TestConfirmReceiptBuyerConfirmsShippedOrder`; `contexts/ordering/order/internal/order/confirm_receipt_test.go` `TestConfirmReceipt_BuyerConfirmsShippedOrder`

#### Scenario: Order receipt: Another user cannot confirm receipt
- **WHEN** the seller, then a different buyer, calls `ConfirmReceipt` on a SHIPPED order
- **THEN** each call fails with `PERMISSION_DENIED` and the order still reads SHIPPED with no `completed_at`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/confirm_receipt_test.go` `TestConfirmReceiptNonBuyerIsPermissionDenied`

#### Scenario: Order receipt: Confirming an order that is not shipped is refused
- **WHEN** the buyer calls `ConfirmReceipt` on their PAID order, and again on an order that is already COMPLETED
- **THEN** each call fails with `FAILED_PRECONDITION` and the order status and `completed_at` are unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/confirm_receipt_test.go` `TestConfirmReceiptNotShippedIsFailedPrecondition`

#### Scenario: Order receipt: Buyer may confirm while their return is open
- **WHEN** the buyer calls `ConfirmReceipt` on their SHIPPED order that has one PENDING return, and on another SHIPPED order that has one APPROVED return
- **THEN** each call succeeds, each order reads COMPLETED with `return_window_ends_at` set, and each return keeps its status
- **VERIFIED BY**: `order` `internal/order` `TestConfirmReceiptAllowedWithOpenReturn`

#### Scenario: Order receipt: Confirming an unknown order is not found
- **WHEN** the buyer calls `ConfirmReceipt` with an order id that does not exist
- **THEN** the call fails with `NOT_FOUND`
- **VERIFIED BY**: `order` `internal/rpc` `TestConfirmReceiptUnknownOrderNotFound`

#### Scenario: Order receipt: Anonymous caller cannot confirm receipt
- **WHEN** a caller without a token calls `ConfirmReceipt` through the gateway
- **THEN** the call fails with `UNAUTHENTICATED` and no order changes
- **VERIFIED BY**: `gateway` `internal/edge` `TestConfirmReceiptRequiresToken`

#### Scenario: Order receipt: Confirm is forwarded by the gateway
- **WHEN** a logged-in buyer calls `OrderService/ConfirmReceipt` through the gateway
- **THEN** the gateway forwards it to `order` with the buyer's token and answers with the completed order instead of `unimplemented`
- **VERIFIED BY**: `gateway` `internal/edge` `TestConfirmReceiptForwarded`

#### Scenario: Order receipt: A buyer cannot complete through UpdateOrderStatus
- **WHEN** the buyer calls `UpdateOrderStatus` to COMPLETED on their SHIPPED order
- **THEN** the call fails with `PERMISSION_DENIED` and the order still reads SHIPPED
- **VERIFIED BY**: `contexts/ordering/order/internal/order/transitions_test.go` `TestUpdateOrderStatus_BuyerCannotComplete`

#### Scenario: Order receipt: An order that is not delivered cannot be confirmed

- **WHEN** the buyer calls `ConfirmReceipt` on a SHIPPED order before its delivery, after it, and once more
- **THEN** the first call is refused as not delivered, the second completes the order and the third is refused
- **VERIFIED BY**: `contexts/ordering/order/internal/order` `TestReceiptNeedsADelivery`

### Requirement: Returns are accepted only inside the return window

`CreateReturnRequest` SHALL accept a return only when the order is delivered and is SHIPPED, or COMPLETED with now before `return_window_ends_at`. An order that is SHIPPED or COMPLETED without a delivery SHALL get `FAILED_PRECONDITION` with the reason `ORDER_NOT_DELIVERED`. An order in PENDING, PAID or CANCELLED SHALL get `FAILED_PRECONDITION` ("order cannot be returned in its current status"). A COMPLETED order at or after `return_window_ends_at` SHALL get `FAILED_PRECONDITION` with the message "return window closed". The store SHALL check status, window and the mark of `OrderReturnsClosed` again under the lock of the order; an order with the mark SHALL be refused with "return window closed". One window applies to every category. The cap rules (`CreateReturnCapped`: refund amount within the order total minus the non-rejected returns) and buyer ownership SHALL stay as they are. A created return SHALL write one `ReturnChanged` outbox row with the status PENDING in the same transaction as the insert, keyed by the order id, with the event id `return-changed:<return id>:pending`, carrying the return id, order id, buyer id, seller id, the stored amounts, the reason code and the creation time. A refused request SHALL write no row.

#### Scenario: Order receipt: Return on a shipped order is accepted and announced
- **WHEN** the buyer creates a return of 200000 on their delivered SHIPPED order
- **THEN** the return reads PENDING and `order.events` carries exactly one `ReturnChanged` with the status PENDING for it with the buyer, the seller and `refund_amount` 200000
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

### Requirement: Lifecycle durations are env config, validated at startup

`order` SHALL read `AUTO_COMPLETE_AFTER` (default 168h), `RETURN_WINDOW` (default 360h), `RETURN_AUTO_APPROVE_AFTER` (default 72h), `RETURN_AUTO_REFUND_AFTER` (default 72h) and `SHIP_BY_AFTER` (default 48h) as Go durations at startup. A value that does not parse or is not positive SHALL stop startup with an error naming the variable. `AUTO_COMPLETE_AFTER` SHALL count from the delivery of the parcel. A stamped deadline SHALL be computed from the value in force at the moment of the stamp and SHALL NOT be recomputed.

#### Scenario: Order receipt: Defaults apply when nothing is set
- **WHEN** `order` starts with none of the five variables set
- **THEN** the settings read 168h, 360h, 72h, 72h and 48h
- **VERIFIED BY**: `order` `internal/config` `TestLifecycleDurationDefaults`

#### Scenario: Order receipt: A malformed duration stops startup
- **WHEN** `order` starts with `RETURN_WINDOW=abc`
- **THEN** startup fails with an error naming `RETURN_WINDOW`
- **VERIFIED BY**: `order` `internal/config` `TestLifecycleDurationMalformedRejected`

#### Scenario: Order receipt: A zero or negative duration stops startup
- **WHEN** `order` starts with `AUTO_COMPLETE_AFTER=0s`, then with `SHIP_BY_AFTER=-1h`
- **THEN** each start fails with an error naming the variable
- **VERIFIED BY**: `order` `internal/config` `TestLifecycleDurationNonPositiveRejected`

#### Scenario: Return endings: An unusable refund delay stops startup
- **WHEN** `order` starts with `RETURN_AUTO_REFUND_AFTER=abc`, then with `RETURN_AUTO_REFUND_AFTER=0s`
- **THEN** each start fails with an error naming `RETURN_AUTO_REFUND_AFTER`
- **VERIFIED BY**: `contexts/ordering/order/internal/config/config_test.go` `TestLifecycleDurationMalformedRejected`, `contexts/ordering/order/internal/config/config_test.go` `TestLifecycleDurationNonPositiveRejected`

### Requirement: The status table lists the completion actors

`transitions.go` SHALL list `Shipped -> Completed` for the actors buyer and system only. `UpdateOrderStatus` SHALL resolve only seller and admin classes, so the buyer and system rows are reachable only through `ConfirmReceipt` and the sweep. A COMPLETED or CANCELLED order SHALL stay terminal.

#### Scenario: Order receipt: The table allows buyer and system to complete only from shipped
- **WHEN** `AllowedFrom(Completed, buyer)` and `AllowedFrom(Completed, system)` are evaluated, and `AllowedFrom(Completed, ...)` for each actor is checked against PAID
- **THEN** buyer and system get exactly `[Shipped]` and no actor gets PAID or PENDING
- **VERIFIED BY**: `order` `internal/order` `TestTransitionsCompletedActors`

#### Scenario: Order receipt: A completed order cannot be reopened or cancelled
- **WHEN** the buyer calls `CancelOrder` on a COMPLETED order
- **THEN** the call fails with `FAILED_PRECONDITION` and the order still reads COMPLETED
- **VERIFIED BY**: `contexts/ordering/order/internal/order/confirm_receipt_test.go` `TestConfirmReceipt_CompletedOrderCannotBeReopenedOrCancelled`

## REMOVED Requirements

### Requirement: A shipped order completes by itself after the auto-complete window

**Reason**: The window counts from the delivery, not from the hand-over.

**Migration**: Replaced by "A delivered order completes by itself after the auto-complete window".

### Requirement: Every completion emits one OrderCompleted fact

**Reason**: The seller no longer completes an order.

**Migration**: Replaced by "A completion by the buyer or the system emits one OrderCompleted fact".
