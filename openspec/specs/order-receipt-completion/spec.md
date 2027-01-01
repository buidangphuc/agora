# order-receipt-completion Specification

## Purpose
`order` completes orders on buyer confirmation or after the auto-complete window, enforces the return window, auto-approves unanswered returns and stamps ship-by deadlines.

## Requirements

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

### Requirement: A return the seller does not answer is approved by the system

When a return is created, `order` SHALL set its `auto_approve_at` to the creation time plus `RETURN_AUTO_APPROVE_AFTER` (default 72 hours). The lifecycle sweep SHALL move every PENDING return whose `auto_approve_at` is at or before now to APPROVED through the `TransitionReturn` compare-and-set with actor system, at most 100 per run, oldest first. This pass SHALL NOT approve a return that is REJECTED, APPROVED or REFUND_DECIDED, and SHALL NOT write an undo or an `UndoDecided` row. An approved return is then answered by the seller or an admin through `DecideReturn`, or refunded by the later refund pass at its own deadline (`return-refund-settlement`). The system actor SHALL NOT be reachable through any RPC.

#### Scenario: Order receipt: Unanswered return is approved after the window
- **WHEN** a return stays PENDING past its `auto_approve_at` and the auto-approve pass runs
- **THEN** the return reads APPROVED and `order.events` carries no `UndoDecided` for it
- **VERIFIED BY**: `contexts/ordering/order/internal/order/sweep_receipt_test.go` `TestAutoApproveUnansweredReturn`

#### Scenario: Order receipt: A return inside its answer window is not approved
- **WHEN** the sweep runs while a PENDING return's `auto_approve_at` is in the future
- **THEN** the return stays PENDING
- **VERIFIED BY**: `order` `internal/order` `TestAutoApproveBeforeDeadlineNoOp`

#### Scenario: Order receipt: Rejected return is never auto-approved
- **WHEN** the seller rejects a return and its `auto_approve_at` then passes and the sweep runs
- **THEN** the return still reads REJECTED
- **VERIFIED BY**: `contexts/ordering/order/internal/order/sweep_receipt_test.go` `TestAutoApproveSkipsRejected`

#### Scenario: Order receipt: Approved return is not touched by the sweep
- **WHEN** the seller approves a return and the auto-approve pass runs after `auto_approve_at`
- **THEN** the return still reads APPROVED, its `updated_at` is unchanged, and the pass reports zero approvals
- **VERIFIED BY**: `order` `internal/order` `TestAutoApproveSkipsApproved`

#### Scenario: Order receipt: Seller answer racing the auto-approve produces one transition
- **WHEN** the seller rejects a return at the same moment the sweep approves it
- **THEN** exactly one transition is applied (the return reads REJECTED or APPROVED, never both) and the loser gets `FAILED_PRECONDITION` or skips the row
- **VERIFIED BY**: `order` `internal/order` `TestAutoApproveRacesSellerAnswerOneTransition`

#### Scenario: Order receipt: Auto-approved return is refunded through the existing path
- **WHEN** the seller moves an auto-approved return to REFUND_DECIDED
- **THEN** the return reads REFUND_DECIDED and `order.events` carries exactly one `UndoDecided` for it
- **VERIFIED BY**: `contexts/ordering/order/internal/app/wiring_test.go` `TestRunSweepApprovesAReturnLeftUnansweredPastTheWindow`, `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestReturnRefund_Handler`

#### Scenario: Order receipt: A caller cannot request the system approve
- **WHEN** a buyer calls `DecideReturn` to approve their PENDING return
- **THEN** the call fails with `PERMISSION_DENIED` and the return stays PENDING
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/return_refund_test.go` `TestReturnRefund_Handler`

#### Scenario: Order receipt: The auto-approve pass handles at most one batch per run
- **WHEN** 250 PENDING returns are past `auto_approve_at` and the sweep runs once
- **THEN** exactly 100 returns become APPROVED, oldest first, and the rest follow in the next two runs
- **VERIFIED BY**: `order` `internal/order` `TestAutoApproveBatchBound`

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

### Requirement: Seller ship-by deadline is stamped once and never cancels an order

When an order moves to PAID, `order` SHALL set `ship_by` to `paid_at` plus `SHIP_BY_AFTER` (default 48 hours), and the `OrderPaidEvent` row written in the same transaction SHALL carry `seller_id` and `ship_by`. When a cash-on-delivery order is placed, `ship_by` SHALL be `created_at` plus `SHIP_BY_AFTER` and the `OrderPlaced` event SHALL carry it; an online-pay order SHALL have no `ship_by` until paid. A cancelled order SHALL keep whatever `ship_by` it had. `ship_by` SHALL NOT change after it is set. When `ship_by` passes, nothing SHALL cancel the order or change its status or `updated_at`; the only effects SHALL be the once-only `ship_reminder_sent_at` stamp and its `OrderShipReminder` event, defined in `order-lifecycle-guards`.

#### Scenario: Order receipt: Payment stamps ship_by and the paid event carries it
- **WHEN** an online order is paid at time T
- **THEN** the order reads `ship_by` equal to T plus the configured value and its `OrderPaidEvent` carries the same `ship_by` and the order's `seller_id`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/confirm_receipt_test.go` `TestGetOrder_LifecycleDeadlinesOnTheWire`

#### Scenario: Order receipt: A cash-on-delivery order gets ship_by at placement
- **WHEN** a buyer places a COD order
- **THEN** the order reads `ship_by` equal to its creation time plus the configured value and its `OrderPlaced` carries the same `ship_by`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/confirm_receipt_test.go` `TestGetOrder_LifecycleDeadlinesOnTheWire`

#### Scenario: Order receipt: An unpaid online order has no ship_by
- **WHEN** a buyer places an online-pay order that is still PENDING
- **THEN** the order reads no `ship_by` and its `OrderPlaced` carries none
- **VERIFIED BY**: `contexts/ordering/order/internal/store/order_completion_test.go` `TestOrderCompletion`

#### Scenario: Order receipt: A passed ship_by only reminds the seller
- **WHEN** a PAID order's `ship_by` passes without a shipment and the sweep runs
- **THEN** the order stays PAID with the same `ship_by` and `updated_at`, and the sweep writes one `OrderShipReminder` row for it and no other row
- **VERIFIED BY**: `contexts/ordering/order/internal/order/sweep_receipt_test.go` `TestPassedShipByDoesNotChangeOrder`

#### Scenario: Order receipt: A changed config does not move an existing ship_by
- **WHEN** `SHIP_BY_AFTER` is changed after an order was paid
- **THEN** that order still reads its original `ship_by`
- **VERIFIED BY**: `order` `internal/store` `TestShipByIsSnapshottedAtPayment`

### Requirement: An order says once when it can no longer be returned

The lifecycle sweep SHALL write one `OrderReturnsClosed` to the outbox and set `orders.returns_closed_at` in one transaction for each order that is COMPLETED, whose `return_window_ends_at` has passed that has no open return, and whose undos are all BOOKED (`undo-follow-up`). It SHALL do the same for each CANCELLED order that has an undo, as soon as all its undos are BOOKED, whatever its status was before the cancel and whatever its returns and their cash say; a transfer that is still on its way or stuck SHALL hold neither. Completed and cancelled orders SHALL be read apart, at most 100 of each in one run. A return SHALL be open while it is PENDING or APPROVED, for 7 days after it was REJECTED and after a claim or a hold that held all its goods ended without a refund (`dispute-holds`), while its cash is in SELLER_OWES, SELLER_SAYS_PAID or SELLER_OWES_RULED (`cash-refund-claims`), while a hold of it is open, and until the time that a closed hold gave the buyer is over (`dispute-holds`). The release of a CANCELLED order SHALL NOT look at holds. The sweep SHALL lock the order and then read the returns and the undos in a second statement. Orders that were completed before this change SHALL be handled the same way. The event SHALL say in `all_goods_undone` whether an undo of the order took back all its goods, read from the undos and not from amounts. The event key SHALL be the order id and the event id `order-returns-closed:<order id>`.

#### Scenario: Returns closed: Which orders
- **WHEN** the sweep runs over orders that are paid, shipped, completed in their window, and completed after it with a return that is pending, approved, decided with the cash owed, reported or ruled, rejected yesterday, rejected 8 days ago, decided and paid online, or decided with the cash settled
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

#### Scenario: Returns closed: All goods undone
- **WHEN** the sweep closes an order without an undo, one with a partial return, one whose goods went back by a return and a goodwill refund, and one without an undo whose goods were paid by vouchers
- **THEN** `all_goods_undone` is true for the third only
- **VERIFIED BY**: `contexts/ordering/order/internal/store/returns_closed_pg_test.go` `TestTheClosingSaysWhetherAllGoodsWereUndone`

#### Scenario: Returns closed: An undo that is not booked holds the money

- **WHEN** the window of three completed orders has ended, with an undo that waits, one that is refused, and one that is booked with its money stuck
- **THEN** only the third gets the event, and the others get it with the first run after their undo was booked
- **VERIFIED BY**: `contexts/ordering/order/internal/order/returns_closed_test.go` `TestAnUndoThatIsNotBookedHoldsTheOrder`

#### Scenario: Returns closed: A cancelled order

- **WHEN** orders are cancelled from PENDING, PAID and SHIPPED, online and cash on delivery, one with an open return and one with cash that is owed, and their undos are booked one after another
- **THEN** each gets one event with `all_goods_undone` after its undo was booked and none before
- **VERIFIED BY**: `contexts/ordering/order/internal/order/returns_closed_test.go` `TestACancelledOrderIsReleasedWhenItsUndoIsBooked`

#### Scenario: Returns closed: An index serves the cancelled orders

- **WHEN** the query for cancelled orders is explained with 10000 released ones
- **THEN** it uses `orders_cancelled_unreleased_idx`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/returns_closed_pg_test.go` `TestTheSweepOfCancelledOrdersUsesItsIndex`

#### Scenario: Returns closed: No reward follows a cancelled order

- **WHEN** `referral` reads `OrderReturnsClosed` of an order that was cancelled and never completed
- **THEN** the closing is stored, and no reward is created, released or voided
- **VERIFIED BY**: `contexts/growth/referral/internal/store/attribution_pg_test.go` `TestTheClosingOfACancelledOrderChangesNoReward`

#### Scenario: Returns closed: The hold is read through its index

- **WHEN** the query of the sweep and the one of the reported cash are explained with a generic plan
- **THEN** they use `orders_returns_unclosed_idx` and `order_undos_reported_idx`, and both read the holds through `order_dispute_holds_order_idx`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/index_plan_pg_test.go` `TestTheSweepsWithALiteralUseTheirPartialIndex`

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

### Requirement: One rule offers a dispute and accepts it

`ListOrderUndos` SHALL offer the buyer the action DISPUTE, and `OpenDisputeHold` SHALL accept a dispute, by one rule: the return is REJECTED and its order is SHIPPED, or COMPLETED with now before `return_window_ends_at`; the return is REJECTED, its order is SHIPPED or COMPLETED and the rejection is less than 7 days old; its cash is in SELLER_OWES and the return was approved 3 days ago or more; its cash is in SELLER_SAYS_PAID for less than 7 days. In every other case there SHALL be no dispute, and also while a confirmed hold is open, for a released or cancelled order, for a rejection for which a ruling could give nothing, and for a rejection or a report of cash that was disputed already and ended by a ruling or a rejected dispute. Cash that is still owed after a rejected dispute SHALL be disputable again 3 days after its end (`dispute-holds`). Time that a closed hold gave back SHALL be added. A hold that was not announced SHALL be taken over by a new try; in the minute after a try this is the one call that is accepted and not offered. The age of a rejection SHALL be counted from `order_returns.status_changed_at`, which every status change of a return sets, the age of an approval from the same column before the decision, stored on the undo, and the age of a report of cash from the undo. The rule SHALL be computed from the order at the time of the call and never stored. `OrderReturn` SHALL NOT carry it.

#### Scenario: Order receipt: A rejected return on a shipped order can escalate
- **WHEN** the seller rejects a return on a SHIPPED order and the buyer reads it with `ListOrderUndos`
- **THEN** the return is in RETURN_REJECTED and allows DISPUTE
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/can_escalate_test.go` `TestCanEscalateRejectedOnShipped`

#### Scenario: Order receipt: A rejected return inside the window after completion can escalate
- **WHEN** the order is COMPLETED, the window is open, and the buyer reads its REJECTED return
- **THEN** DISPUTE is allowed
- **VERIFIED BY**: `order` `internal/rpc` `TestCanEscalateRejectedInsideWindow`

#### Scenario: Order receipt: A rejected return cannot escalate after the window closes
- **WHEN** the order is COMPLETED, its `return_window_ends_at` has passed, the rejection is 7 days old, and the buyer reads its REJECTED return
- **THEN** DISPUTE is not allowed
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/can_escalate_test.go` `TestCanEscalateFalseAfterWindowCloses`

#### Scenario: Order receipt: A return that is not rejected cannot escalate
- **WHEN** the buyer reads a PENDING, an APPROVED and a REFUND_DECIDED return on a SHIPPED order
- **THEN** none of them allows DISPUTE
- **VERIFIED BY**: `order` `internal/rpc` `TestCanEscalateFalseUnlessRejected`

#### Scenario: Order receipt: The list offers a dispute per return
- **WHEN** an order has one REJECTED and one PENDING return and the buyer calls `ListOrderUndos`
- **THEN** the REJECTED return allows DISPUTE and the PENDING one does not
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/can_escalate_test.go` `TestTheListOffersADisputePerReturn`

#### Scenario: COD claims: A late rejection can be disputed after the window
- **WHEN** a return was REJECTED 6 days ago and the return window of its completed order has closed
- **THEN** a dispute is allowed, and no longer from the seventh day on
- **VERIFIED BY**: `contexts/ordering/order/internal/order/can_escalate_test.go` `TestCanEscalateTable`

#### Scenario: Cash refund: Reported cash can be disputed for 7 days
- **WHEN** the cash of a return is in SELLER_SAYS_PAID for 6 days, then for 8 days before the sweep ran
- **THEN** `ListOrderUndos` offers DISPUTE in the first case only
- **VERIFIED BY**: `contexts/ordering/order/internal/order/can_escalate_test.go` `TestCanEscalateTable`, `contexts/ordering/order/internal/rpc/cod_claims_test.go` `TestReportedCashCanBeDisputed`

#### Scenario: Cash refund: Owed cash can be disputed 3 days after the approval
- **WHEN** a return was approved 2 days ago and the seller decided it at once, then 4 days ago, a third was approved 3 days ago and the system decided it just now, and another is APPROVED, not decided, for 4 days
- **THEN** a dispute is refused, then allowed, allowed for the third, and refused for the return that is not decided
- **VERIFIED BY**: `contexts/ordering/order/internal/order/can_escalate_test.go` `TestCanEscalateTable`

#### Scenario: COD claims: Every status change restarts the clock
- **WHEN** a return is approved and then rejected
- **THEN** `status_changed_at` moves with each change
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_claims_test.go` `TestEveryMoveStampsTheTimeOfTheStatus`

#### Scenario: Cash refund: Cash by ruling cannot be disputed again
- **WHEN** the buyer reads a return whose cash is in SELLER_OWES_RULED, CASH_DONE or CASH_CLOSED, and another buyer reads it
- **THEN** DISPUTE is not allowed, and the other buyer gets `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/can_escalate_test.go` `TestCanEscalateTable`, `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestNobodyElseReadsTheUndos`
