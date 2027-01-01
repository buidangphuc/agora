## MODIFIED Requirements

### Requirement: What an order gives back never passes what was paid

`orders` SHALL hold the goods and the shipping that were paid, fixed at placement, and what is undone of each, and a CHECK SHALL keep the second at or below the first. A goodwill refund (`goodwill-refunds`) SHALL count as undone with the goods and the shipping it names. An open claim SHALL reserve from its request until it is decided or rejected: one without goods its stored amounts, a return of goods what its units take from the value of each line together with the units of the other open returns, and its stored shipping. A new claim without goods, a goodwill refund and a ruling on a rejected claim without goods SHALL take at most what is left without these reserves. A return of goods, and the decision of any open claim, SHALL take what is not undone at that moment, so that together they give the same in every order and never pass what was paid. Of a claim without goods that a ruling decides after its rejection, what is no longer left as goods SHALL be asked as shipping. A claim that finds nothing left SHALL be decided with the value 0. The stored amounts of an open claim SHALL NOT change with its decision.

#### Scenario: Undo record: A goodwill refund counts as undone

- **WHEN** 100000 of the goods of a shipped order of 429000 are given back, then a return of 82396 is decided and the goodwill refund is sent again
- **THEN** 182396 goods are undone, and the undo of the return has `before_value` 100000, 7107 xu and 75289 dong
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_test.go` `TestAGoodwillRefundCountsAsUndone`

#### Scenario: Undo record: Open claims never pass what was paid

- **WHEN** random claims and goodwill refunds of one order are recorded and the claims are decided in a random order
- **THEN** each new claim and each goodwill refund takes at most what the open claims leave, each decision at most what is not undone, and what is undone never passes the goods or the shipping paid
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

- **WHEN** a claim of 100000 for damage without goods is open on the worked order of 397000 goods and 32000 shipping, all units are then returned as defective, and the two are decided in both orders, and with the first one rejected before and after the decision of the return
- **THEN** 397000 goods and 32000 shipping are undone in all four cases, the claim that is decided last in the first two takes 297000 or 0 goods, and no further claim is needed
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestTheOrderOfDecisionsDoesNotChangeTheSum`, `contexts/ordering/order/internal/store/undo_property_test.go` `TestTwoDecisionsGiveTheSameInBothOrders`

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

- **WHEN** 82396 and then the rest of the same paid order are asked for as not received, without goods, and decided
- **THEN** the undos have goods 82396 and 314604, shipping 0 and 32000, and only the second has `all_goods_undone`
- **AND** the outbox holds `UndoDecided` before `ReturnChanged` for each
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

`order` SHALL set `UndoDecided.closes_goods` for the undo that closes the goods of an order that were open before it: a cancel, a return after which every unit of the order counts as undone, when goods were paid a return or a goodwill refund with which the undone goods reach what was paid for them, and, when vouchers paid all goods, a claim without goods for a parcel that was not received once all the shipping is undone. `all_goods_undone` SHALL follow the same rule and SHALL stay true for later undos, except that a goodwill refund never has it when vouchers paid all goods. Shipping that is given back for any other reason SHALL NOT close the goods. A goodwill refund of the shipping alone SHALL NOT set it, and a later undo of goods that are closed SHALL NOT set it again.

#### Scenario: Undo record: The goods are closed once

- **WHEN** an order with 30000 shipping whose goods a shop voucher paid wholly gets a goodwill refund of 30000 and is then cancelled because its parcel was lost, every unit of another one is returned, and a paid order of 392000 dong and 37000 xu gets a goodwill refund of 20000 and is then cancelled
- **THEN** the flag is false for both goodwill refunds and true for the two cancels and the return, and an undo after goods that are closed does not have it
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_plan_test.go` `TestOneUndoClosesTheGoods`, `contexts/ordering/order/internal/events/undo_test.go` `TestTheEventSaysWhichUndoClosesTheGoods`

#### Scenario: Return lines: The last unit closes the goods and not the shipping

- **WHEN** an order with 30000 shipping whose goods a platform voucher paid wholly gets a claim without goods of 30000 as damaged and then a return of each of its two units, and another paid order has all units returned out of a change of mind
- **THEN** only the last unit closes the goods of each, with the voucher of the goods for the first, the sold count falls once for each, and the claim of the shipping closes nothing
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_lines_pg_test.go` `TestTheLastUnitClosesTheGoods`

#### Scenario: Return lines: A parcel that never came gives the voucher back

- **WHEN** the buyer of a delivered order with 30000 shipping, whose goods a platform voucher of 100000 paid, claims 30000 as not received without goods, and on equal orders 20000 and then 10000 with that reason, and 30000 as damaged
- **THEN** the first undo and the later one of the second order close the goods, take the voucher of 100000 back and lower the sold count once, the third order keeps its voucher and its count, and the undo of 30000 costs the seller the 125000 that he was credited
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_lines_pg_test.go` `TestAParcelThatNeverCameGivesTheVoucherBack`

## ADDED Requirements

### Requirement: A unit is returned once

A return of goods SHALL name lines of its order and units. Under the lock of the order row, the units of a line in PENDING and APPROVED claims and in undos SHALL never pass the quantity of the line; a request that would SHALL fail with `FAILED_PRECONDITION`, reason `RETURN_UNITS_TAKEN`, the line and the units that are left. The units of a rejected and of a closed claim SHALL be free at once. Every line of an order SHALL keep its value, its place and its stock reservation from the placement on, and the values SHALL sum to what was paid for goods.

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
- **THEN** values sum to the goods paid, each line has its own reservation, the claim is one without goods and can still be decided with its stored amount, and the way down and up again succeeds
- **VERIFIED BY**: `contexts/ordering/order/internal/store/migration_test.go` `TestOlderOrdersGetTheirLines`

### Requirement: The shipping fee follows the fault

A return of goods SHALL give back what is left of the shipping when the goods of the order are closed after it, because every unit counts as undone or because the undone goods reach what was paid for them, and either the reason is not the buyer's fault or a ruling decides it, and nothing of it else. CHANGED_MIND and OTHER SHALL be the buyer's fault, every other reason SHALL NOT. The reason of the return that closes the goods SHALL decide. A claim without goods SHALL be able to ask for shipping only after all goods that are left, only for a reason that is not the buyer's fault, and only while at least one unit of the order is neither undone nor in an open claim.

#### Scenario: Return lines: A change of mind pays for the delivery

- **WHEN** every unit of the worked order of 397000 goods and 32000 shipping is returned out of a change of mind, in another case as defective, and in a third as defective for one line and then out of a change of mind for the rest
- **THEN** the first gives 397000 and no shipping, the second 429000, and the third no shipping; after the first a claim for the 32000 fails with `NOTHING_TO_RETURN`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestAChangeOfMindPaysForTheDelivery`

#### Scenario: Return lines: The shipping follows the undo that completes the units

- **WHEN** two claims of one unit each, both defective, are open and are decided one after the other
- **THEN** the first gives no shipping and the second all of it, also when the one that was asked first is decided last
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestTheShippingFollowsTheLastUnit`

#### Scenario: Return lines: A missing and a broken unit

- **WHEN** one of two units of 100000 never came and the other is broken, shipping was 30000, and the buyer claims 100000 as not received and then returns the broken unit, or returns the broken unit and then claims 130000 as not received
- **THEN** both orders give back 200000 goods and 30000 shipping, and no claim names a unit that never came
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestAMissingAndABrokenUnit`

#### Scenario: Return lines: The fee can follow the goods

- **WHEN** 397000 of the worked order were refunded as not received without goods, and the buyer claims the other 32000 with the same reason, and in another case as OTHER
- **THEN** the first claim is accepted and the payment of the order is given back in full, and the second fails with `NOTHING_TO_RETURN`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_lines_pg_test.go` `TestTheFeeCanFollowTheGoods`

#### Scenario: Return lines: Every kind, reason, payment and state

- **WHEN** the table test walks 2 kinds, 7 reasons, 3 ways of paying and 8 states of an order
- **THEN** each case is accepted or refused with the code, and gives the shipping, the channel and the stock state, of the tables in the design of change `return-lines-contract`; a reason without a row fails the test
- **VERIFIED BY**: `contexts/ordering/order/internal/store/claim_table_test.go` `TestEveryClaimFollowsTheTable`
