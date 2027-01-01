## MODIFIED Requirements

### Requirement: An order says once when it can no longer be returned

The lifecycle sweep SHALL write one `OrderReturnsClosed` to the outbox and set `orders.returns_closed_at` in one transaction for each order that is COMPLETED, whose `return_window_ends_at` has passed that has no open return, and whose undos are all BOOKED (`undo-follow-up`). It SHALL do the same for each CANCELLED order that has an undo, as soon as all its undos are BOOKED, whatever its status was before the cancel and whatever its returns and their cash say; a transfer that is still on its way or stuck SHALL hold neither. Completed and cancelled orders SHALL be read apart, at most 100 of each in one run. A return SHALL be open while it is PENDING or APPROVED, for 7 days after it was REJECTED and after a claim that held all its goods ended without a refund (`dispute-holds`), while its cash is in SELLER_OWES, SELLER_SAYS_PAID or SELLER_OWES_RULED (`cash-refund-claims`), while a hold of it is open, and until the time that a closed hold gave the buyer is over (`dispute-holds`). The release of a CANCELLED order SHALL NOT look at holds. The sweep SHALL lock the order and then read the returns and the undos in a second statement. Orders that were completed before this change SHALL be handled the same way. The event SHALL say in `all_goods_undone` whether an undo of the order took back all its goods, read from the undos and not from amounts. The event key SHALL be the order id and the event id `order-returns-closed:<order id>`.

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

### Requirement: One rule says whether the buyer can dispute a return

`CreateReturnRequest`, `GetReturnRequest`, `DecideReturn` and the cash RPCs SHALL set `OrderReturn.can_escalate` to true only in these cases: the return is REJECTED and its order is SHIPPED, or COMPLETED with now before `return_window_ends_at`; the return is REJECTED, its order is SHIPPED or COMPLETED and the rejection, or the end of a claim that held all its goods, is less than 7 days old; its cash is in SELLER_OWES and the return was approved 3 days ago or more; its cash is in SELLER_SAYS_PAID for less than 7 days. In every other case it SHALL be false, and also while a confirmed hold is open, for a released order, after a dispute about the same rejection or report ended, and for owed cash in the 3 days after a rejected dispute (`dispute-holds`). An unconfirmed open hold SHALL leave it true. Time that a closed hold gave the buyer SHALL be added. The age of a rejection SHALL be counted from `order_returns.status_changed_at`, which every status change of a return sets, the age of an approval from the same column before the decision, stored on the undo, and the age of a report of cash from the undo. It SHALL be computed from the order at the time of the read, never stored, and any value sent by a client SHALL be ignored. `ListOrderUndos` SHALL offer the buyer DISPUTE by the same rule, except for the minute after a try and for a rejection for which a ruling could give nothing.

#### Scenario: Order receipt: A rejected return on a shipped order can escalate
- **WHEN** the seller rejects a return on a SHIPPED order and the buyer reads it with `GetReturnRequest`
- **THEN** the return reads REJECTED with `can_escalate` true
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/can_escalate_test.go` `TestCanEscalateRejectedOnShipped`

#### Scenario: Order receipt: A rejected return inside the window after completion can escalate
- **WHEN** the order is COMPLETED, the window is open, and the buyer reads its REJECTED return
- **THEN** `can_escalate` is true
- **VERIFIED BY**: `order` `internal/rpc` `TestCanEscalateRejectedInsideWindow`

#### Scenario: Order receipt: A rejected return cannot escalate after the window closes
- **WHEN** the order is COMPLETED, its `return_window_ends_at` has passed, and the buyer reads its REJECTED return
- **THEN** `can_escalate` is false
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/can_escalate_test.go` `TestCanEscalateFalseAfterWindowCloses`

#### Scenario: Order receipt: A return that is not rejected cannot escalate
- **WHEN** the buyer reads a PENDING, an APPROVED and a REFUND_DECIDED return on a SHIPPED order
- **THEN** each reads `can_escalate` false
- **VERIFIED BY**: `order` `internal/rpc` `TestCanEscalateFalseUnlessRejected`

#### Scenario: Order receipt: The list offers a dispute per return
- **WHEN** an order has one REJECTED and one PENDING return and the buyer calls `ListOrderUndos` and `GetReturnRequest` for each
- **THEN** the REJECTED return allows DISPUTE and reads `can_escalate` true, and the PENDING one does not allow it and reads false
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/can_escalate_test.go` `TestTheListOffersADisputePerReturn`

#### Scenario: Order receipt: A client-sent can_escalate is ignored
- **WHEN** a buyer sends `CreateReturnRequest` with `can_escalate` true in the request body
- **THEN** the created PENDING return reads `can_escalate` false
- **VERIFIED BY**: `order` `internal/rpc` `TestCreateReturnIgnoresClientCanEscalate`

#### Scenario: COD claims: A late rejection can be disputed after the window
- **WHEN** a return was REJECTED 6 days ago and the return window of its completed order has closed
- **THEN** `can_escalate` is true, and false from the seventh day on
- **VERIFIED BY**: `contexts/ordering/order/internal/order/can_escalate_test.go` `TestCanEscalateTable`

#### Scenario: Cash refund: Reported cash can be disputed for 7 days
- **WHEN** the cash of a return is in SELLER_SAYS_PAID for 6 days, then for 8 days before the sweep ran
- **THEN** `can_escalate` is true, then false, and `ListOrderUndos` offers DISPUTE in the first case only
- **VERIFIED BY**: `contexts/ordering/order/internal/order/can_escalate_test.go` `TestCanEscalateTable`, `contexts/ordering/order/internal/rpc/cod_claims_test.go` `TestReportedCashCanBeDisputed`

#### Scenario: Cash refund: Owed cash can be disputed 3 days after the approval
- **WHEN** a return was approved 2 days ago and the seller decided it at once, then 4 days ago, a third was approved 3 days ago and the system decided it just now, and another is APPROVED, not decided, for 4 days
- **THEN** `can_escalate` is false, then true, true for the third, and false for the return that is not decided
- **VERIFIED BY**: `contexts/ordering/order/internal/order/can_escalate_test.go` `TestCanEscalateTable`

#### Scenario: COD claims: Every status change restarts the clock
- **WHEN** a return is approved and then rejected
- **THEN** `status_changed_at` moves with each change
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cod_claims_test.go` `TestEveryMoveStampsTheTimeOfTheStatus`

#### Scenario: Cash refund: Cash by ruling cannot be disputed again
- **WHEN** the buyer reads a return whose cash is in SELLER_OWES_RULED, CASH_DONE or CASH_CLOSED, and another buyer reads it
- **THEN** `can_escalate` is false, and the other buyer gets `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/ordering/order/internal/order/can_escalate_test.go` `TestCanEscalateTable`, `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestNobodyElseReadsTheUndos`
