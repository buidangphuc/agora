# undo-record Specification

## Purpose
Says how `order` decides every cancel and return as one record with fixed amounts, within what the buyer paid, and announces it once.

## Requirements

### Requirement: A return is decided through DecideReturn

`OrderService.DecideReturn` SHALL let the seller of the return and a member of staff with `return.decide` approve a PENDING return, reject a PENDING or APPROVED one and refund an APPROVED one now, however the order was paid. It SHALL replace `UpdateReturnStatus`, which SHALL no longer exist. A decision that the status does not allow SHALL fail with `FAILED_PRECONDITION` and reason `RETURN_STATUS_NOT_ALLOWED`. A decided refund SHALL be final. A return of a CANCELLED order SHALL NOT be approved or refunded, with the same reason, because the cancel gave everything back. A cancel closes the PENDING and APPROVED claims, so they cannot be rejected either.

#### Scenario: Undo record: One call for both ways of paying

- **WHEN** the seller approves and then refunds a return of an order paid online and one of a cash-on-delivery order
- **THEN** both read `REFUND_DECIDED`, and the undo of the second is in SELLER_OWES
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/decide_return_test.go` `TestDecideReturnIsOneCallForBothWaysOfPaying`

#### Scenario: Undo record: A decision out of order is refused

- **WHEN** the seller refunds a PENDING or a REJECTED return, approves a decided one, or sends no decision
- **THEN** the first three fail with `RETURN_STATUS_NOT_ALLOWED`, the last with `INVALID_ARGUMENT`, and nothing is written
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/decide_return_test.go` `TestADecisionOutOfOrderIsRefused`

#### Scenario: Undo record: Only the seller and staff decide

- **WHEN** a visitor, the buyer, another seller, a member of staff without `return.decide` and a service call `DecideReturn`
- **THEN** the visitor gets `UNAUTHENTICATED`, the others `PERMISSION_DENIED`, and the return keeps its status
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/decide_return_test.go` `TestOnlyTheSellerAndStaffDecideAReturn`

#### Scenario: Undo record: A cancelled order takes no more returns

- **WHEN** an order with a PENDING and an APPROVED return is CANCELLED, and the seller and staff approve the first, refund the second and reject both
- **THEN** approving, refunding and rejecting fail with `RETURN_STATUS_NOT_ALLOWED` and no undo is written for a claim
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cancelled_order_test.go` `TestACancelledOrderTakesNoMoreReturns`

#### Scenario: Undo record: A cancel and a decision at once

- **WHEN** the cancel of an order and the refund of its approved return run at the same time, 20 times
- **THEN** the undos of each order take its value once, and no call fails with an internal error
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cancelled_order_test.go` `TestACancelAndADecisionAtOnce`

### Requirement: Every change of a claim and of its cash is said once

`order` SHALL write one `ReturnChanged` in the transaction that gives a return a status: PENDING with its request, APPROVED, REJECTED, REFUND_DECIDED and CLOSED, with the previous status and who did it. It SHALL write one `UndoProgressed` in the transaction that moves the cash of an undo, with the previous state, the cash and the xu, and one for every other change of its stage (`undo-stages`). A move of the cash that leaves a shown dispute as it is SHALL write none, because the stage stays IN_DISPUTE. The event ids SHALL be `return-changed:<return_id>:<status>` and `undo-progressed:<undo_id>:<version>`, where the version counts the stages of the undo from 1 at its decision. A dispute that opens or ends and leaves the status of a claim as it is SHALL be told by one `ReturnChanged` with the same status twice, the id `return-disputed:<return_id>:<dispute_id>:<opened or closed>` and the time at which it opened or ended. A ruling for the buyer that finds nothing left to give SHALL write none, also when the dispute was shown, because the event would read as a dispute that the buyer lost (`order-dispute-refund`). For a decision, `UndoDecided` SHALL come before `ReturnChanged`. A cancel SHALL close each PENDING or APPROVED claim of its order with the actor of the cancel, and that `ReturnChanged` SHALL come before the `UndoDecided` of the cancel. A change that is refused or already made SHALL write none.

#### Scenario: Undo record: A return tells its way

- **WHEN** a return is requested by its buyer, approved by the sweep and decided by staff, another is rejected by the seller, and each of these calls comes twice
- **THEN** the outbox holds one `ReturnChanged` per status with the actors BUYER, SYSTEM, STAFF and SELLER, and `UndoDecided` before the one of REFUND_DECIDED
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_changed_test.go` `TestAReturnTellsEachStatusOnce`

#### Scenario: Undo record: The cash tells its way

- **WHEN** the cash of one undo is reported and confirmed, of another reported and ended by the sweep, and of a third closed by staff
- **THEN** each move wrote one `UndoProgressed` with the previous state, the cash, the xu and the next version, and a refused report wrote none
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cash_claim_test.go` `TestEachMoveOfTheCashIsToldOnce`

#### Scenario: Undo record: A cancel closes the open claims

- **WHEN** an order with a pending, an approved, a rejected and a decided claim is cancelled
- **THEN** the two open claims read CLOSED with one `ReturnChanged` each before the undo, the other two keep their status and nothing changes a closed claim afterwards
- **VERIFIED BY**: `contexts/ordering/order/internal/store` `TestACancelClosesTheOpenClaims`; `contexts/ordering/order/internal/app/wiring_test.go` `TestAClosedClaimIsAnnouncedByTheRunningService`

#### Scenario: Undo record: A dispute about a rejection is told at both ends

- **WHEN** a rejected return is disputed, announced twice and then lost
- **THEN** the outbox holds three `ReturnChanged`: the rejection, the opening with the stage IN_DISPUTE, and the end with the stage RETURN_REJECTED and the stage before IN_DISPUTE, with three different ids and rising times
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestADisputeAboutARejectionIsToldAtBothEnds`

### Requirement: What an order gives back never passes what was paid

`orders` SHALL hold the goods and the shipping that were paid, fixed at placement, and what is undone of each, and a CHECK SHALL keep the second at or below the first. A goodwill refund (`goodwill-refunds`) SHALL count as undone with the goods and the shipping it names. An open claim SHALL reserve from its request until it is decided or rejected: one without goods its amount, a return of goods what its units take from the value of each line together with the units of the other open returns, and its stored shipping. A new claim, a goodwill refund and a ruling on a rejected claim SHALL take at most what is left without these reserves. An open hold SHALL reserve the goods and the shipping that it stores (`dispute-holds`) against a new claim, a goodwill refund and the ruling on a claim that was disputed later. The decision of an open claim SHALL take what is not undone at that moment. So a claim without goods SHALL always be decided with its full amount, the sum of two open claims SHALL NOT depend on which is decided first or on whether one is rejected before or after the other is decided, except for the shipping of two returns with different faults that take the last units together, and no sum SHALL pass what was paid. A return that finds nothing left SHALL be decided with the value 0. The stored amounts of an open claim SHALL NOT change with its decision.

#### Scenario: Undo record: A goodwill refund counts as undone

- **WHEN** 100000 of the goods of a shipped order of 429000 are given back, then a return of 82396 is decided and the goodwill refund is sent again
- **THEN** 182396 goods are undone, and the undo of the return has `before_value` 100000, 7107 xu and 75289 dong
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestAGoodwillRefundCountsAsUndone`

#### Scenario: Undo record: Open claims never pass what was paid

- **WHEN** random claims and goodwill refunds of one order are recorded and the claims are decided in a random order
- **THEN** each new claim and each goodwill refund takes at most what the open claims leave, each claim without goods is decided with its full amount, and what is undone never passes the goods or the shipping paid
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_plan_test.go` `TestOpenClaimsNeverPassWhatWasPaid`

#### Scenario: Undo record: Any series closes exactly

- **WHEN** a random order gets claims, rejections, decisions, goodwill refunds and a cancel in a random order
- **THEN** no cap is passed, `before_value` of each undo is the sum of what was undone before it, and what is undone in the end is at most the value of the order
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_property_test.go` `TestAnySeriesOfUndosKeepsTheCaps`

#### Scenario: Return lines: No open return is starved by rounding

- **WHEN** several returns of one unit each are open on a line whose value does not divide by its units, all units among them, and they are decided in every order
- **THEN** before the decisions nothing of the line is left for a claim without goods or a goodwill refund, and the units together give exactly the value of the line
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_property_test.go` `TestOpenReturnsOfOneLineGiveItsValue`

#### Scenario: Return lines: The order of two decisions does not change the sum

- **WHEN** one of three units of the worked order is claimed as defective and then the other 314604 without goods, and on equal orders 20000 were given back as goodwill and one of three units and then all others are claimed as defective; each pair is decided in both orders, and with either claim rejected before and after the decision of the other
- **THEN** the first pair gives 397000 goods and no shipping in both orders, the second 377000 goods and 32000 shipping, and a rejected claim leaves the other the same sum before and after it
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestTheOrderOfDecisionsDoesNotChangeTheSum`, `contexts/ordering/order/internal/store/undo_property_test.go` `TestTwoOpenClaimsGiveTheSameInBothOrders`

#### Scenario: Return lines: Different faults in the last units

- **WHEN** two claims take all units of the worked order together, one as defective and one out of a change of mind, and they are decided in both orders
- **THEN** 397000 goods are undone in both, and the 32000 shipping only when the one as defective is decided last
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestTheLastReturnDecidesAboutTheFee`

#### Scenario: Return lines: A rejected return holds only what a ruling could give

- **WHEN** the return of the item worth 149812 of a cash order is rejected, the same unit is claimed again and that claim decided, and the seller then gives the other 247188 as goodwill; and on an equal order the unit is not claimed again
- **THEN** the first goodwill refund succeeds, and the second fails with `REFUND_ABOVE_REST` and `goods_left` 247188 when 247189 are asked
- **VERIFIED BY**: `contexts/ordering/order/internal/store/goodwill_test.go` `TestARejectedReturnHoldsOnlyItsFreeUnits`

### Requirement: Every undo is one row, written with the change that caused it

When an order is cancelled, the refund of a return is decided or a goodwill refund is made, `order` SHALL write one row in `order_undos` in the same transaction as the status, under the lock of the order row, and enqueue `UndoDecided` before every other event of the same decision. The id SHALL be `cancel:<order_id>`, `return:<return_id>` or `rpc:<refund_id>`, and `seq` SHALL count the undos of the order from 1. The parts SHALL come from `undocalc` and SHALL never change. For a return of goods `order` SHALL write in the same transaction one row for each returned line with its units, its part of the goods and whether its units count as undone. The undo SHALL start WAITING for its booking (`undo-follow-up`). Its bearer SHALL be the one that the caller of the decision names, and the seller when none is named; a cancel can name one too. The channel SHALL be PROVIDER when the order was paid online, SELLER_CASH for a return and a goodwill refund of any other order, and NONE for a cancel of any other order.

#### Scenario: Undo record: A paid cancel writes one undo before the fact of the order

- **WHEN** a paid order of 392000 dong and 37000 xu is cancelled by its buyer
- **THEN** one undo `cancel:<order_id>` exists with seq 1, channel PROVIDER, goods 397000, shipping 32000, money 392000, xu 37000 and voucher 50000
- **AND** the outbox holds `UndoDecided` and then `OrderCancelled` for the order
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestAPaidCancelWritesOneUndoBeforeTheOlderEvent`

#### Scenario: Undo record: An unpaid cancel records what was never collected

- **WHEN** an unpaid order, a cash-on-delivery order and an order that vouchers paid in full are cancelled
- **THEN** the first two undos have the channel NONE, the full parts and the state NOT_COLLECTED, and the third has the value 0, its whole voucher and the state NOTHING_TO_SEND
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestAnUnpaidCancelRecordsWhatWasNeverCollected`

#### Scenario: Undo record: A return by amount takes goods first, then shipping

- **WHEN** 82396 and then the rest of the goods of the same paid order are asked for as not received, without goods, and decided, and the shipping is then given back as goodwill
- **THEN** the undos have goods 82396, 314604 and 0 and shipping 0, 0 and 32000, and `all_goods_undone` is set from the second on
- **AND** the outbox holds `UndoDecided` before `ReturnChanged` for the first two
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestAReturnByAmountTakesGoodsFirst`

#### Scenario: Undo record: A cash return is the same process

- **WHEN** a return of one of three units, worth 82396, of the same order, bought cash on delivery, is decided
- **THEN** the undo has the channel SELLER_CASH, the same parts and the state SELLER_OWES, and `UndoDecided` carries 7106 xu and 10377 voucher
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestACashReturnIsTheSameProcess`

#### Scenario: Undo record: A failed write leaves the order unchanged

- **WHEN** building or enqueueing `UndoDecided` fails during a cancel and during a decision
- **THEN** the order and the return keep their status, and no undo and no event exist
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestAFailedUndoRollsTheDecisionBack`

#### Scenario: Undo record: Eight decisions at once write one undo

- **WHEN** the seller, the sweep and a ruling decide one approved return at the same time, eight calls in all
- **THEN** one undo and one `UndoDecided` exist, and no call fails with an internal error
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestDecisionsAtOnceWriteOneUndo`

#### Scenario: Undo record: A cancel can be borne by Agora

- **WHEN** the write of a cancel names the bearer AGORA, for an order paid online, for one bought cash on delivery, and once names none
- **THEN** the first two undos and their events have the bearer AGORA with the channels PROVIDER and NONE and the same parts as without a bearer, and the third has the bearer SELLER
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestACancelCanBeBorneByAgora`

#### Scenario: Return lines: The undo keeps its lines

- **WHEN** one of three units is returned, 20000 are given back as goodwill, and the other two units and the second item are returned as defective
- **THEN** the undos have the parts of the plan's example, 294604 goods and 32000 shipping in the last one; their lines sum to their goods, all count as undone, and the goodwill refund has no line
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_lines_pg_test.go` `TestTheUndoKeepsItsLines`

### Requirement: One undo closes the goods of an order

`order` SHALL set `UndoDecided.closes_goods` for the undo that closes the goods of an order that were open before it: a cancel, a return after which every unit of the order counts as undone and, when goods were paid, a return, a claim without goods or a goodwill refund with which the undone goods reach what was paid for them. `all_goods_undone` SHALL follow the same rule and SHALL stay true for later undos. A goodwill refund SHALL NOT close goods that vouchers paid, and once every unit of them is back it SHALL keep the flag. Shipping that is given back SHALL NOT close the goods, and goods that are closed by amount SHALL NOT make the shipping due. A goodwill refund of the shipping alone SHALL NOT close open goods, and a later undo of goods that are closed SHALL NOT set it again.

#### Scenario: Undo record: The goods are closed once

- **WHEN** an order with 30000 shipping whose goods a shop voucher paid wholly gets a goodwill refund of 30000 and is then cancelled because its parcel was lost, every unit of another one is returned, and a paid order of 392000 dong and 37000 xu gets a goodwill refund of 20000 and is then cancelled
- **THEN** the flag is false for both goodwill refunds and true for the two cancels and the return, and an undo after goods that are closed does not have it
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_plan_test.go` `TestOneUndoClosesTheGoods`, `contexts/ordering/order/internal/events/undo_test.go` `TestTheEventSaysWhichUndoClosesTheGoods`

#### Scenario: Return lines: The last unit closes the goods and not the shipping

- **WHEN** an order with 30000 shipping whose goods a platform voucher paid wholly gets a goodwill refund of 30000 and then a return of each of its two units, and another paid order has all units returned out of a change of mind
- **THEN** only the last unit closes the goods of each, with the voucher of the goods for the first, the sold count falls once for each, and the refund of the shipping closes nothing
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_lines_pg_test.go` `TestTheLastUnitClosesTheGoods`

#### Scenario: Return lines: Money without goods closes the goods and not the fee

- **WHEN** the buyer of the worked order claims 397000 as not received without goods and it is decided, and another buyer claims 1 without goods on an order whose goods a platform voucher of 100000 paid, with 30000 shipping
- **THEN** the first undo closes the goods, gives no shipping, takes the voucher of 50000 back and lowers the sold count once, and the seller keeps 32000; the second claim fails with `NOTHING_TO_RETURN`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_lines_pg_test.go` `TestMoneyWithoutGoodsClosesTheGoodsAndNotTheFee`

#### Scenario: Return lines: A goodwill refund keeps the closed goods of vouchers

- **WHEN** an order with 30000 shipping whose goods a platform voucher paid wholly gets a goodwill refund of 10000, a return of every unit out of a change of mind with the value 0, and a goodwill refund of 20000
- **THEN** `all_goods_undone` is false for the first undo and true for the other two, only the return closes the goods, and the sold count falls once
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_plan_test.go` `TestAGoodwillRefundKeepsTheClosedGoodsOfVouchers`, `contexts/ordering/order/internal/store/goodwill_test.go` `TestAGoodwillRefundAfterEveryUnitOfGoodsThatVouchersPaidCameBack`

### Requirement: A unit is returned once

A return of goods SHALL name lines of its order and units. Under the lock of the order row, the units of a line in PENDING and APPROVED claims and in undos SHALL never pass the quantity of the line; a request that would SHALL fail with `FAILED_PRECONDITION`, reason `RETURN_UNITS_TAKEN`, the line and the units that are left. The units of a rejected claim, unless a dispute holds it, and of a closed claim SHALL be free at once. The units of a part SHALL stay taken like those of every undo and SHALL NOT count as undone. Every line of an order SHALL keep its value, its place and its stock reservation from the placement on, and the values SHALL sum to what was paid for goods.

#### Scenario: Return lines: A unit cannot be returned twice

- **WHEN** the buyer of a delivered order with two lines of one unit each asks for the first line twice, once one after the other and once with eight requests at the same time
- **THEN** one claim exists for the unit, every other request fails with `RETURN_UNITS_TAKEN` and 0 units left, although the second line still has value, and one `ReturnChanged` was written
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestAUnitCannotBeReturnedTwice`

#### Scenario: Return lines: Units in any state are counted once

- **WHEN** random claims, rejections, decisions, rulings and goodwill refunds hit one order in a random order
- **THEN** after each step the units in open claims and undos are at most the quantity of each line, an accepted request named only free units, and a decided claim is not counted beside its undo
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_property_test.go` `TestUnitsNeverPassTheLine`

#### Scenario: Return lines: A rejected claim frees its units

- **WHEN** a claim of two units is rejected and the buyer asks for the same two
- **THEN** the second claim is accepted, and a third for one of them fails with `RETURN_UNITS_TAKEN`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestARejectedClaimFreesItsUnits`

#### Scenario: Return lines: The same product in two lines stays apart

- **WHEN** an order has one product once in a bundle and once alone, and the buyer returns the one of the bundle
- **THEN** the value is that of the bundle line with its discount, the other line is still free, and the undo names the reservation of the bundle line
- **VERIFIED BY**: `contexts/ordering/order/internal/order/bundle_test.go` `TestTheSameProductInTwoLinesStaysApart`

#### Scenario: Return lines: A placement keeps the value of its lines

- **WHEN** random checkouts with bundles, both vouchers and xu are placed, and an insert whose line values do not sum to the goods paid is tried
- **THEN** the values sum to the goods paid in every order, each line has its reservation and its place, and the last insert fails and leaves nothing
- **VERIFIED BY**: `contexts/ordering/order/internal/store/placer_test.go` `TestAPlacementKeepsTheValueOfItsLines`

#### Scenario: Return lines: Older orders get their values

- **WHEN** the migration runs on orders with one line, with several, with a bundle line beside a plain one and with an open claim by amount, and on an empty database
- **THEN** values sum to the goods paid, each line has its own reservation, the claim is one without goods and can still be decided with the goods part of its stored amount, and the way down and up again succeeds
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_migration_test.go` `TestOlderOrdersGetTheirLines`

### Requirement: The shipping fee follows the fault

A return of goods SHALL give back what is left of the shipping when every unit of the order counts as undone after it, and either the reason is not the buyer's fault or a ruling decides it, and nothing of it else. Goods that are closed by amount while a unit is left SHALL NOT make it due. CHANGED_MIND and OTHER SHALL be the buyer's fault, every other reason SHALL NOT. The reason of the return that takes the last unit SHALL decide. A claim without goods SHALL never give shipping, for no reason and also not by a ruling; the fee SHALL then come back only by a goodwill refund. A ruling of a part SHALL make no fee due; only a part above the goods of its claim SHALL give some of the shipping, up to the amount that staff awarded: 400000 of 429000 gives 397000 of goods and 3000 of shipping.

#### Scenario: Return lines: A change of mind pays for the delivery

- **WHEN** every unit of the worked order of 397000 goods and 32000 shipping is returned out of a change of mind, in another case as defective, and in a third as defective for one line and then out of a change of mind for the rest
- **THEN** the first gives 397000 and no shipping, the second 429000, and the third no shipping; after the first a claim of 32000 without goods fails with `NOTHING_TO_RETURN`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestAChangeOfMindPaysForTheDelivery`

#### Scenario: Return lines: The shipping follows the undo that completes the units

- **WHEN** two claims of one unit each, both defective, are open and are decided one after the other
- **THEN** the first gives no shipping and the second all of it, also when the one that was asked first is decided last
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestTheShippingFollowsTheLastUnit`

#### Scenario: Return lines: A missing and a broken unit

- **WHEN** one of two units of 100000 never came and the other is broken, shipping was 30000, and the buyer returns the broken unit and then claims the most that he can for the missing one, and on an equal order claims 100000 for the missing one first
- **THEN** the first gives 200000 goods and no shipping, and its highest amount was 100000; on the second the return of the broken unit fails with `CLAIMED_WITHOUT_GOODS`, and a second claim of 100000 without goods is accepted
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestAMissingAndABrokenUnit`

#### Scenario: Return lines: A claim without goods never gives the fee

- **WHEN** 397000 of the worked order are claimed without goods with each reason that fits, 397001 with each of them, and 32000 more after the first was decided
- **THEN** the first are accepted and give no shipping, the second fail with `REFUND_AMOUNT_INVALID`, the third with `NOTHING_TO_RETURN`, and a goodwill refund of the 32000 is accepted
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestAClaimWithoutGoodsNeverGivesTheFee`

#### Scenario: Return lines: Every kind, reason, payment and state

- **WHEN** the table test walks 2 kinds, 7 reasons, 3 ways of paying and 8 states of an order, and then both kinds against every earlier claim of the table
- **THEN** each case is accepted or refused with the code, and gives the shipping, the channel and the stock state, of the tables in the design of change `return-lines-contract`; a reason without a row fails the test
- **VERIFIED BY**: `contexts/ordering/order/internal/store/claim_table_test.go` `TestEveryClaimFollowsTheTable`
