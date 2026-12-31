## MODIFIED Requirements

### Requirement: An order says once when it can no longer be returned

The lifecycle sweep SHALL write one `OrderReturnsClosed` to the outbox and set `orders.returns_closed_at` in one transaction for each order that is COMPLETED, whose `return_window_ends_at` has passed that has no open return, and whose undos are all BOOKED (`undo-follow-up`). It SHALL do the same for each CANCELLED order that has an undo, as soon as all its undos are BOOKED, whatever its status was before the cancel and whatever its returns and their cash say; a transfer that is still on its way or stuck SHALL hold neither. Completed and cancelled orders SHALL be read apart, at most 100 of each in one run. A return SHALL be open while it is PENDING or APPROVED, for 7 days after it was REJECTED, and while its cash is in SELLER_OWES, SELLER_SAYS_PAID or SELLER_OWES_RULED (`cash-refund-claims`). The sweep SHALL lock the order and then read the returns and the undos in a second statement. Orders that were completed before this change SHALL be handled the same way. The event SHALL say in `all_goods_undone` whether an undo of the order took back all its goods, read from the undos and not from amounts. The event key SHALL be the order id and the event id `order-returns-closed:<order id>`.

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
