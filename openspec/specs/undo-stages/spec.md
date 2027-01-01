# undo-stages Specification

## Purpose
Says how `order` computes one stage for every cancel, return and refund, and what it offers, quotes, lists and tells about it.

## Requirements

### Requirement: One function computes the stage

`order` SHALL compute the stage of a claim, a cancel and a refund with one function from the row as it is stored, by the table of the design of change `undo-feedback-contract`. Every read, every event and every staff queue that names a stage SHALL take it from there. A return with a confirmed open hold SHALL be IN_DISPUTE, whatever its claim or its cash says; a hold that no dispute has confirmed SHALL change no stage. For cash that the seller owes, the state of the cash SHALL decide, whatever `payment` answered. A cancel of an order of which nothing was collected SHALL be CANCELLED_NOT_COLLECTED, except when `payment` refused it because money had arrived. A cancel that has nothing left to give back because earlier undos took all SHALL be CANCELLED_ALREADY_REFUNDED. The deadline SHALL come from the times that the sweeps and the right to dispute use; the right to dispute a rejection SHALL never end before it. IN_DISPUTE SHALL have no deadline. A rejection whose dispute was lost SHALL have none, owed cash after a rejected dispute SHALL name the time from which it can be disputed again, and time that a closed hold gave the buyer SHALL move the deadline. While an unconfirmed hold is open and the deadline has passed, readers SHALL get none, because the time stands still and the buyer can still dispute. A rejection for which nothing would be left even without open claims and other holds SHALL name no deadline, neither in the list nor in `ReturnChanged`; while the buyer cannot dispute a rejection for another reason, the list SHALL name none.

#### Scenario: Undo stages: Every state has its stage

- **WHEN** the table test walks every claim status and every kind, channel, money state, booking state, refusal code, value and value undone before that the database allows for an undo, each with and without a confirmed dispute
- **THEN** each gives the stage of the table, none gives UNSPECIFIED, and every stage of the contract is reached; a new state without a row fails the test
- **VERIFIED BY**: `contexts/ordering/order/internal/store/stage_test.go` `TestEveryStateHasItsStage`

#### Scenario: Undo stages: A cancel after a full refund does not say uncollected

- **WHEN** 392000 dong and 37000 xu of a paid shipped order are given back as goodwill and staff cancel the order more than 14 days after its hand-over, without a delivery, and in another case an order that vouchers paid in full is cancelled
- **THEN** the first cancel has value 0 and the stage CANCELLED_ALREADY_REFUNDED, not CANCELLED_NOT_COLLECTED, before and after `payment` booked or refused it, the goodwill refund keeps its own stage, and the second cancel is CANCELLED_NOT_COLLECTED
- **VERIFIED BY**: `contexts/ordering/order/internal/store/stage_pg_test.go` `TestACancelAfterAFullRefundDoesNotSayUncollected`

#### Scenario: Undo stages: A refused booking does not hide the cash

- **WHEN** `payment` refuses the undo of a cash return in SELLER_OWES
- **THEN** the stage stays SELLER_OWES_CASH, the buyer can confirm and the seller can report the cash, and staff find the undo in the queue REFUSED
- **VERIFIED BY**: `contexts/ordering/order/internal/store/stage_pg_test.go` `TestARefusedBookingDoesNotHideTheCash`

#### Scenario: Undo stages: Late money that was refused is not called uncollected

- **WHEN** the undo of an unpaid cancel is refused with ABOVE_RECEIPT, staff ask again, and `payment` books it with 392000 of late money
- **THEN** the stages are REFUND_REFUSED, REFUND_REFUSED and MONEY_ON_THE_WAY, and never CANCELLED_NOT_COLLECTED in between
- **VERIFIED BY**: `contexts/ordering/order/internal/store/stage_pg_test.go` `TestLateMoneyThatWasRefusedIsNotCalledUncollected`

#### Scenario: Undo stages: The deadline is the one that acts

- **WHEN** the deadline of each stage is compared with the time at which the sweep acts or the right to dispute begins or ends, for shipped, completed and cancelled orders
- **THEN** they are equal, except that the right to dispute a rejection on a shipped order has no end and is only never over before the deadline, a stage without such a time has none, a rejection whose dispute was lost has none, owed cash after a rejected dispute names the third day after it, time that a closed hold gave is counted, a rejection and a report with an unconfirmed hold keep their deadline until it passes and have none after it, and the deadline of a rejection does not move to an earlier time when the order completes
- **VERIFIED BY**: `contexts/ordering/order/internal/store/stage_test.go` `TestTheDeadlineIsTheOneThatActs`

### Requirement: The parties and staff read one list per order

`OrderService.ListOrderUndos` SHALL answer the buyer, the seller and a user with `return.view`, `refund.view` or `dispute.view` every claim of the order with its refund and every cancel and goodwill refund without a claim, newest first, each with its stage, deadline, money and xu, with the part that is the shipping fee, and a return with its kind and its lines: those of the claim, and once it is decided those of the undo with their value. For a claim that is not decided the money, the xu and the shipping fee SHALL be what the refund would give now, marked as estimated. For an order that was never paid the money SHALL be what came late, else 0. The list SHALL come from one snapshot, and a failure of any read SHALL fail the call. A claim whose refund cannot be calculated SHALL stay in the list, marked and without an amount, with only the actions that need no calculation. The buyer SHALL NOT get the bearer, the voucher part, the net of the seller or a note of staff, and the seller no booking state, no refusal and no note of staff. The seller and staff SHALL get the state of the stock and the units that can be sold again, and the buyer SHALL NOT. The titles of the lines SHALL go to the parties and to staff with `return.view` only. While a dispute is shown, every reader SHALL get whether the seller reported the cash, and with an undo that a ruling wrote what was awarded. Only staff SHALL get the id of the dispute, since when it holds the money, and whether it is not announced yet, and only while the hold is open. Only the seller and staff SHALL get whether the money of the order waits for the ruling: in IN_DISPUTE, for an order that was paid online and is not released. The note of the buyer SHALL reach staff with `return.view` only. The note that staff get SHALL be the reason of the close of a cash, and without one the note of the goodwill refund.

#### Scenario: Undo list: Online and cash orders read the same

- **GIVEN** the same delivered order of 392000 dong and 37000 xu once paid online and once in cash, each with a goodwill refund of 20000, an open return of 82396 and a rejected one
- **WHEN** the buyer lists both
- **THEN** both lists have the same three rows with the same kinds, amounts and estimates, and differ only in the channel, which is that of the way of paying, and in the stage and deadline of the goodwill refund
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestOnlineAndCashOrdersReadTheSame`

#### Scenario: Undo list: Each reader gets the own fields

- **WHEN** the buyer, the seller, a member with `return.view`, one with `refund.view`, one with `dispute.view` and a member of staff who is also the seller list an order with every kind of undo
- **THEN** each gets exactly the fields of the table of the design, the note of the buyer does not reach the members with `refund.view` or `dispute.view` alone, and no note of staff reaches a party
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestEachReaderGetsTheOwnFields`

#### Scenario: Undo list: Staff read why a cash claim was closed

- **GIVEN** a goodwill refund in cash, with its note, whose cash staff closed with a reason
- **WHEN** a member with `refund.view` lists the order
- **THEN** the note of staff is the reason of the close
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestStaffReadWhyACashClaimWasClosed`

#### Scenario: Undo list: Nobody else reads it

- **WHEN** a visitor, another buyer, another seller, a member with `order.view` alone and a service call it, and the buyer names an unknown order
- **THEN** the visitor gets `UNAUTHENTICATED`, the next four `PERMISSION_DENIED`, and the buyer `NOT_FOUND`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestNobodyElseReadsTheUndos`

#### Scenario: Undo list: An unpaid cancel names no money

- **WHEN** a cash-on-delivery order of 392000 dong and 37000 xu is cancelled and its undo is listed, and later 392000 arrive late for another unpaid order
- **THEN** the first row has 0 money and 37000 xu, and the second 392000 money with the channel NONE
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestAnUnpaidCancelNamesNoMoney`

#### Scenario: Undo list: A failed read is not an empty list

- **WHEN** the read of the order, of the claims or of the undos fails
- **THEN** the call fails with an error and answers no row
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestAFailedReadIsNotAnEmptyList`

#### Scenario: Undo list: A claim that cannot be calculated hides nothing

- **WHEN** the buyer, the seller and staff list an order with impossible amounts that has a pending claim and an earlier refund whose cash is owed
- **THEN** both rows are there, the claim is marked, names no amount and offers the seller and staff REJECT but not APPROVE, the cash keeps its actions, and REQUEST_RETURN is not offered
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestAClaimThatCannotBeCalculatedHidesNothing`

#### Scenario: Undo list: The number of queries does not grow

- **WHEN** orders with 1 and with 30 undos, claims and holds are listed
- **THEN** both make the same number of queries
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_input_pg_test.go` `TestTheListNeedsAFixedNumberOfQueries`

#### Scenario: Return lines: The seller reads the fee before he answers

- **WHEN** the seller and the buyer list an order whose units are all in one pending claim as defective, one with the same claim out of a change of mind, one whose first claim was decided and whose second one returns the last unit, and one with a pending claim of all goods without goods coming back
- **THEN** the first row has 32000 as shipping fee, the second 0, and in the third the decided row keeps its 0 and the pending one names the fee, with money and xu that hold it, and the last has 0
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestTheShippingFeeStandsBesideTheAmount`

#### Scenario: Return lines: Each reader gets the lines that concern him

- **WHEN** the buyer, the seller, a member with `return.view` and one with `refund.view` list an order with a claim of two lines, a decided return whose stock went back and a claim without goods
- **THEN** all four read lines and units, the last one without titles, only the seller and staff the state of the stock and the units that can be sold again, the claim without goods has no line, and the queues of staff show the same
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_list_test.go` `TestEachReaderGetsTheLines`

#### Scenario: Undo list: A dispute reads the same for everybody

- **GIVEN** a rejected return and a reported cash, each with a confirmed hold, and a third return with an unconfirmed one
- **WHEN** the buyer, the seller and a member with `dispute.view` list the orders
- **THEN** the first two are IN_DISPUTE since the confirmation, without a deadline, the second with `cash_reported`, the third keeps its stage, only the member gets the dispute id, the time of the first try and the mark of the third, and `order_money_held` is true for the seller and the member on the first, which was paid online, and never for the buyer
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/dispute_hold_pg_test.go` `TestADisputeReadsTheSameForEverybody`

### Requirement: The allowed actions are the rules of the writes

`order` SHALL name for each row the actions that the caller may take, and for the buyer whether a return can be requested, of goods or without, and the order be cancelled. RECORD_GOODS_BACK SHALL be offered to the seller while the stock of a return waits for his word, in every stage. It SHALL take them from the functions that guard the writes and SHALL keep no second table. RETRY_BOOKING SHALL be offered only for a refused undo, one without an answer for 15 minutes and one whose money is on its way for 3 days. DISPUTE SHALL be offered to the buyer by the rule of `dispute-holds`, CLOSE_CASH not while a hold is open, and CLOSE_DISPUTE_HOLD to staff with `dispute.decide`. In IN_DISPUTE the buyer SHALL keep CONFIRM_CASH and the seller REPORT_CASH_PAID by the state of the cash. Every write SHALL check again.

#### Scenario: Undo actions: Offered exactly when accepted

- **WHEN** the test walks every state of a claim and an undo, without a hold, with an unconfirmed one of 1 second, of 2 minutes and of 24 hours, with a confirmed one and after a lost dispute, on an order on the road, a delivered, a completed and a cancelled one, for the buyer, the seller, staff with each permission and a stranger, and makes the call of every action, for DISPUTE `OpenDisputeHold` by the service with `order.dispute_hold` and the id of the caller as the buyer
- **THEN** an action is offered exactly when the call is accepted, and a refused call changes nothing; RETRY_BOOKING is accepted whenever it is offered, and may be accepted where it is not; the state with the unconfirmed hold of 1 second is the one exception by name: there DISPUTE is accepted from the buyer and not offered
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_actions_pg_test.go` `TestAnActionIsOfferedExactlyWhenItIsAccepted`

#### Scenario: Undo actions: A buyer can ask for what is left

- **WHEN** a buyer lists a delivered order with a rejected return, one with a refund of a part, one that was given back in full, one whose goods all came back out of a change of mind, one whose goods were all refunded without coming back, one with a claim without goods for a part, one of three units worth 100000 in three open claims of one unit each, one whose goods vouchers paid and whose units are all in open claims, one after its return window, and one on the road
- **THEN** REQUEST_RETURN is offered for the first two and for the one with a claim for a part, and not for the others
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_actions_pg_test.go` `TestABuyerCanAskForWhatIsLeft`

### Requirement: A quote is the decision without the write

`OrderService.QuoteUndo` SHALL answer a new return and a cancel to the buyer, the refund of a claim to the seller and staff with `return.decide`, and a goodwill refund to the seller and staff with `payment.refund`. A new return SHALL be quoted by the same kind, reason, units and amount as it is requested, and the answer SHALL name for each line of the order the units that can still be returned, for a claim without goods the highest amount, which is the same for every reason, and whether a claim without goods blocks a return of goods. The quote SHALL NOT ask for the note or the request key. An ask for a new return that names neither units nor an amount SHALL answer only what is left, also when a return of goods is blocked. It SHALL read the order, its lines, its claims and its undos in one snapshot and pass them to the same functions as the decision. It SHALL write nothing, lock nothing and audit nothing, and SHALL refuse with the reasons of the call that it previews. The voucher part SHALL be 0 for the buyer, and the money 0 when nothing was collected.

#### Scenario: Undo quote: The decision gives what the quote said

- **WHEN** random orders with random claims, rejections, refunds and rulings get a quote of each kind, for a new return of both kinds with every reason that fits, OTHER without its note too, and then the call with the same content
- **THEN** the stored amounts of a claim are those of its quote, and goods, shipping, money, xu, channel and voucher of a decision are those of the quote just before it; a decision right after the request gives at least the quoted goods, and more only when another open return had cut the quote; where the quote was refused the call is refused with the same reason
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_quote_property_test.go` `TestTheDecisionGivesWhatTheQuoteSaid`

#### Scenario: Undo quote: The buyer sees money and xu before asking

- **WHEN** the buyer of a delivered order of 392000 dong and 37000 xu quotes one of three units, then all goods as defective after 20000 were given back, the same out of a change of mind, and then 397000 without goods
- **THEN** the first answers 75290 money and 7106 xu, the second 377000 goods and 32000 shipping, the third 377000 goods and no shipping, and the last fails with `REFUND_AMOUNT_INVALID`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_quote_test.go` `TestTheBuyerSeesMoneyAndXuBeforeAsking`

#### Scenario: Undo quote: A cancel after a goodwill refund names the rest

- **WHEN** 20000 of a paid order of 392000 dong and 37000 xu were given back and its buyer quotes the cancel, and the buyer of an unpaid order does the same
- **THEN** the first answers 373724 money and 35276 xu, and the second 0 money and its xu
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_quote_test.go` `TestACancelAfterAGoodwillRefundNamesTheRest`

#### Scenario: Undo quote: Nobody quotes the order of somebody else

- **WHEN** a stranger, a visitor, a service, the buyer for a goodwill refund, the seller for a new return of goods and one without, and a member without the permission of the case call it
- **THEN** the visitor gets `UNAUTHENTICATED` and the others `PERMISSION_DENIED`, also when the refund would be refused, and the order is unchanged
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_quote_test.go` `TestNobodyQuotesTheOrderOfSomebodyElse`

#### Scenario: Return lines: The quote names what is left

- **WHEN** an order of three units of one line and one of another has one unit returned, one in an open claim and a rejected claim for the last item, and the buyer quotes without units, once without a reason, once as not received and once as OTHER
- **THEN** the first line has 1 unit left and the second 1, the highest amount is each time the goods that are neither undone nor in the open claim, without the shipping, a return is not blocked, the parts are 0, and nothing is written
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_quote_test.go` `TestTheQuoteNamesWhatIsLeft`

#### Scenario: Return lines: The quote says that a return is blocked

- **WHEN** the buyer of the worked order has a pending claim of 100000 without goods and quotes without units and amount, one unit as defective and 297000 without goods, and the same after the claim was rejected
- **THEN** the first answers that a return is blocked and the highest amount 297000, the second fails with `CLAIMED_WITHOUT_GOODS`, the third answers 297000 goods and no shipping; after the rejection no return is blocked, the highest amount is 397000 and the unit gives 82396
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_quote_test.go` `TestTheQuoteSaysThatAReturnIsBlocked`

### Requirement: Staff find open work in queues

`OrderService.ListUndoWork` SHALL answer the claims that wait for the seller, the undos that are not booked, refused, stuck or on their way, the cash that is owed or owed by a ruling, and the returns with an open hold, oldest first, each with the time since when it is in the queue and whether it is late. The limits SHALL be the constants from which the alerts count, and the time SHALL be the one from which they count; for an undo that waits for `payment` it starts again with a repeat by staff. A claim that cannot be calculated SHALL be a marked row and SHALL NOT fail the page. The queues of claims and cash SHALL need `return.view`, IN_DISPUTE `dispute.view`, the others `refund.view`. IN_DISPUTE SHALL count the age of a hold from its first try; a hold SHALL be late after 5 days, and after 24 hours when no dispute was announced for it. It SHALL answer for every queue that the caller may open the count, up to 1000, and the oldest time.

#### Scenario: Undo queues: Each row is in its queue

- **WHEN** 25 undos, claims and holds of every state are read queue by queue and page by page
- **THEN** each open one appears once in its queue, a disputed cash also in the queue of its cash, oldest first, with the same stage as `ListOrderUndos`, closed ones do not appear, and the counts equal the rows
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_work_pg_test.go` `TestEachRowIsInItsQueue`

#### Scenario: Undo queues: Page and alert use the same limits

- **WHEN** undos wait for 14 and 16 minutes, one that was decided 3 days ago and refused was asked again 1 minute ago, and transfers are on their way for 2 and 4 days
- **THEN** exactly the second of the first two and the second transfer are late, the one asked again is not, and the gauge counts the same ones as the page
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_work_pg_test.go` `TestPageAndAlertUseTheSameLimits`

#### Scenario: Undo queues: A repeat starts the wait again

- **WHEN** an undo has waited for `payment` for 16 minutes and staff repeat it
- **THEN** it stays in NOT_BOOKED with the time of the repeat, is not late, offers no RETRY_BOOKING, the gauge does not count it, and no `UndoProgressed` is written
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_work_pg_test.go` `TestARepeatStartsTheWaitAgain`

#### Scenario: Undo queues: One claim does not close the page

- **WHEN** a claim that cannot be calculated is the oldest of 25 that wait, and staff read WAITING_SELLER and the queue of returns page by page
- **THEN** both show all 25, that one marked and with REJECT, and nothing fails
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_work_pg_test.go` `TestOneClaimDoesNotCloseThePage`

#### Scenario: Undo queues: A right opens only its queues

- **WHEN** a member with `return.view`, one with `refund.view`, one with `dispute.view`, one with `order.view`, the seller and a service ask for each queue and for the counts
- **THEN** the first three get their queues and counts of these only, a queue of another right and all calls of the last three fail with `PERMISSION_DENIED`, and an unknown queue or cursor fails with `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_work_test.go` `TestARightOpensOnlyItsQueues`

#### Scenario: Undo queues: The table is not read as a whole

- **WHEN** each statement of the queues and of the counts is explained with a generic plan, 100000 closed undos and 10000 closed holds
- **THEN** each uses its partial index or the index of claims by status, and none does a sequential scan
- **VERIFIED BY**: `contexts/ordering/order/internal/store/undo_work_pg_test.go` `TestTheQueuesReadOnlyTheirIndexes`

### Requirement: A change of stage is told once

`order` SHALL write one `UndoProgressed` in the transaction that changes the stage of a decided undo: a step of the cash, an answer of `payment`, a repeat by staff, or the start or the end of a dispute about its cash. It SHALL carry the stage before and after, the deadline, the money that goes back, who acted and a version that rises by one with each change; the event id SHALL be `undo-progressed:<undo_id>:<version>`. The stage before and the stage after SHALL both be read with the hold as it stands under the lock of the undo. `money_state` SHALL be the true state of the cash, also in IN_DISPUTE. An answer or a call that leaves the stage as it is SHALL write none. `UndoDecided` and `ReturnChanged` SHALL carry the stage that they start. The events SHALL say whether the person who acted is the buyer or the seller, also when that person acted as staff, and SHALL NOT carry the id of that person. They SHALL say whether the account of the buyer or the seller was erased, however long ago.

#### Scenario: Undo stages: Money that is stuck twice is told twice

- **WHEN** an undo is booked, on its way, stuck, on its way again, stuck again and paid, and every answer arrives twice
- **THEN** the outbox holds five events with the versions 2 to 6 and different ids, and none is missing
- **VERIFIED BY**: `contexts/ordering/order/internal/store/stage_change_pg_test.go` `TestMoneyThatIsStuckTwiceIsToldTwice`

#### Scenario: Undo stages: An answer that changes no stage is silent

- **WHEN** `payment` answers with a new version that changes only the commission, the net or the confirmation of cash, and repeats its state every day for a week
- **THEN** the undo has the new amounts and no `UndoProgressed` is written
- **VERIFIED BY**: `contexts/ordering/order/internal/store/stage_change_pg_test.go` `TestAnAnswerThatChangesNoStageIsSilent`

#### Scenario: Undo stages: A failed event leaves the answer unapplied

- **WHEN** building or writing the event fails while an answer is applied, and the answer is delivered again
- **THEN** the first delivery leaves version, booking and money as they were, and the second applies them with one event
- **VERIFIED BY**: `contexts/ordering/order/internal/store/stage_change_pg_test.go` `TestAFailedEventLeavesTheAnswerUnapplied`

#### Scenario: Undo stages: An answer and the cash at once

- **WHEN** an answer of `payment` and a report or a confirmation of the cash of the same undo run at the same time, 20 times
- **THEN** no call fails with an internal error or a deadlock, the versions have no gap, and the last event has the stored stage
- **VERIFIED BY**: `contexts/ordering/order/internal/store/stage_change_pg_test.go` `TestAnAnswerAndTheCashAtOnce`

#### Scenario: Undo stages: The event knows the party behind a role

- **WHEN** a seller refunds, a member of staff who sells refunds a return of the own order, another member does it, the timer does it and the buyer confirms the cash
- **THEN** `actor_is_seller` is true for the first two, `actor_is_buyer` for the last, both are false for the others, and no event and no log line holds the id of the member
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/undo_actor_test.go` `TestTheEventKnowsThePartyBehindARole`

#### Scenario: Undo stages: The event knows an erased party

- **WHEN** the buyer of an order with owed cash is erased and the seller reports the cash 20 days later, and the seller of a completed order is erased and its buyer asks for a return
- **THEN** `buyer_erased` is true in the first event and `seller_erased` in the second, the other mark is false in each, and an event of another order has neither
- **VERIFIED BY**: `contexts/ordering/order/internal/store/stage_change_pg_test.go` `TestTheEventKnowsAnErasedParty`

#### Scenario: Undo stages: An approval names the expected parts

- **WHEN** a return of 82396 of the order of 392000 dong and 37000 xu is approved by the seller and another by the timer, and the refund of a third cannot be calculated
- **THEN** the first two events carry 75290 money, 7106 xu and the time of the automatic decision, and the third approval fails and writes nothing
- **VERIFIED BY**: `contexts/ordering/order/internal/store/return_changed_test.go` `TestAnApprovalNamesTheExpectedParts`

#### Scenario: Undo stages: An answer during a dispute does not end it

- **GIVEN** owed cash with a confirmed hold whose undo waits for `payment`
- **WHEN** `payment` refuses the undo, staff ask again, and `payment` books it
- **THEN** the stage stays IN_DISPUTE and no `UndoProgressed` is written
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestAnAnswerDuringADisputeDoesNotEndIt`

#### Scenario: Undo stages: An answer and a dispute at once

- **WHEN** an answer of `payment` and the announcement or the ruling of a dispute about the same undo run at the same time, 20 times
- **THEN** no call fails with an internal error or a deadlock, the versions have no gap, and the last event has the stored stage
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestAnAnswerAndADisputeAtOnce`

### Requirement: A rejection names its reason

`DecideReturn` SHALL need a `ReturnRejectReason` for a rejection and SHALL refuse one for any other decision, both with `INVALID_ARGUMENT` before anything is read or written. `order` SHALL store the reason with the return, send it with `ReturnChanged` and show it in the list. For staff the audit entry SHALL name it.

#### Scenario: Rejection reason: It is stored, sent and audited

- **WHEN** the seller rejects a return with GOODS_USED and staff reject another with OTHER
- **THEN** both returns, their events and their rows in the list carry the reason, and the audit entry of the second names it
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/decide_return_test.go` `TestARejectionNamesItsReason`

#### Scenario: Rejection reason: Missing or misplaced

- **WHEN** a rejection has no reason or an unknown number, and an approval has one
- **THEN** each fails with `INVALID_ARGUMENT`, the return keeps its status and no audit entry exists
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/decide_return_test.go` `TestARejectionWithoutAReasonIsRefused`
