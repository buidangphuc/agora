# dispute-holds Specification

## Purpose
`order` holds the money of a return before a dispute exists, follows the dispute to its end, and lets staff close a hold that no dispute confirmed.

## Requirements

### Requirement: A dispute holds the money before it exists

`OrderService.OpenDisputeHold` SHALL check and hold in one transaction under the lock of the order row: the return belongs to the named order, the order to the named buyer, and the return can be disputed. It SHALL answer the seller, the most that a ruling for the buyer can give now, and whether only all of it can be given. For a claim without an undo that SHALL be the value of the undo that a ruling would write, beside the open claims of the order and beside the holds that were opened before its own, and 0 when these leave no goods although goods that were paid are not undone; for cash that is decided the money part of its undo. A ruling SHALL use the same limit. The hold SHALL store the goods and the shipping of the limit, and these SHALL be what it reserves, not the amounts that the buyer asked for. From the answer on the order SHALL NOT be released, the sweep SHALL NOT end the cash, what the hold stores SHALL be kept from new returns and from goodwill, and staff SHALL NOT close the cash. A hold that no dispute has confirmed SHALL be taken over by the next try with its new dispute id, also after the time to dispute has passed, as long as a ruling could still give something; its age SHALL count from the first try. It SHALL write no event and change no stage. An empty field or a dispute id that stands for another hold SHALL be `INVALID_ARGUMENT`; an unknown return, another order or another buyer `NOT_FOUND`; a confirmed open hold `ALREADY_EXISTS` with the reason `DISPUTE_OPEN`; every other return `FAILED_PRECONDITION` with the reason `DISPUTE_NOT_ALLOWED`.

#### Scenario: Dispute hold: An open dispute stops the release

- **GIVEN** a completed order paid online whose return was rejected
- **WHEN** the buyer disputes on day 6, the return window ends, and the sweep runs on day 8 and on day 30
- **THEN** no `OrderReturnsClosed` exists and `returns_closed_at` is empty
- **AND** the event is written with the first run after staff ruled for the seller
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestAnOpenDisputeStopsTheRelease`

#### Scenario: Dispute hold: The answer names what can be awarded

- **GIVEN** a delivered order of 392000 dong and 37000 xu, once online and once in cash
- **WHEN** a rejected return of 429000, on an equal order one of 82396, and on a third, in cash, a decided return of 82396 that the seller reported as paid are held
- **THEN** the limits are 429000, 82396 and 75290, only the last is fixed, and each answer names the seller
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestTheHoldNamesWhatCanBeAwarded`

#### Scenario: Dispute hold: Two disputes share what is left

- **GIVEN** an online order of 500000 with three rejected returns: R1 of 300000, R2 of 300000 and R3 of 500000
- **WHEN** the buyer disputes R1, R2 and R3 in this order, and staff give everything for R2 first and then for R1
- **THEN** the limits are 300000 and 200000, the hold of R3 is refused with `DISPUTE_NOT_ALLOWED`, and the rulings give 200000 and 300000
- **AND** after R1 is lost on an equal order, R3 can be disputed with the limit 300000
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestTwoDisputesShareWhatIsLeft`

#### Scenario: Dispute hold: A second try takes the hold over

- **WHEN** the buyer tries with the dispute id d1 on day 6 and with d2 on day 8 after a rejection, without an announcement in between
- **THEN** one open hold exists, it names d2, its age counts from day 6, and no event was written
- **AND** a try after the announcement of d2 fails with `DISPUTE_OPEN`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestASecondTryTakesTheHoldOver`

#### Scenario: Dispute hold: The hold and the release never both win

- **WHEN** a hold and the sweep reach 20 orders at the end of their time at the same moment
- **THEN** each order has either the hold or the event, a refused hold reads `DISPUTE_NOT_ALLOWED`, and no call ends in a deadlock
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestAHoldAndTheReleaseNeverBothWin`

#### Scenario: Dispute hold: Only engagement can hold

- **WHEN** a visitor, the buyer, a member with `dispute.decide` and `order.dispute_hold` in the token, and a service with `order.read` call it, and then a service with `order.dispute_hold`
- **THEN** the visitor gets `UNAUTHENTICATED`, the next three `PERMISSION_DENIED`, nothing is held for them, and the last one holds
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/dispute_hold_test.go` `TestOnlyEngagementCanHold`

#### Scenario: Dispute hold: What does not fit is refused

- **WHEN** a call leaves out a field, names an unknown return, another order, another buyer, a pending return, a return of a released order, and a dispute id that stands for the hold of another return
- **THEN** the codes are `INVALID_ARGUMENT`, three times `NOT_FOUND`, twice `FAILED_PRECONDITION` with `DISPUTE_NOT_ALLOWED`, and `INVALID_ARGUMENT`, and nothing is held
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/dispute_hold_pg_test.go` `TestWhatCannotBeHeldIsRefused`

### Requirement: A rejection and a report can each be disputed once

One function SHALL say whether the buyer can dispute a return. The offer in `ListOrderUndos` and the check of `OpenDisputeHold` SHALL both use it. It SHALL say no while a confirmed hold is open, for a released and for a cancelled order, and when a dispute about the present rejection or the present report of paid cash already ended by a ruling or by a rejection of the dispute. Else it SHALL say yes for a rejection on a SHIPPED order, or on a COMPLETED one for 7 days and while the return window is open; for owed cash from 3 days after the approval, and after a rejected dispute again from 3 days after its end; and for reported cash for 7 days. For a return without an undo it SHALL say yes only when the limit of `OpenDisputeHold` is at least 1. When a claim without goods held all the goods of the order and ends without a refund, the 7 days of a rejection SHALL count from that end. When staff closed a hold without a dispute, the time that it took SHALL be added, until the state of the return changes. When that hold held all the goods, each other rejected return that it blocked SHALL have 7 days from the close. When a dispute about a rejected return ends without a refund, by a ruling for the seller or by a rejection of the dispute, and its hold, confirmed or not, held all the goods, each other rejected return that it blocked SHALL likewise have 7 days from that end; the return of that dispute SHALL get none, and no longer time SHALL be cut. When the seller reported the cash after the last try and staff reject the dispute, the buyer SHALL have 7 days from then to dispute the report. An unconfirmed hold SHALL NOT take the right away: DISPUTE SHALL be offered again 1 minute after the last try, and the call SHALL be accepted at once.

#### Scenario: Dispute right: Every state has its answer

- **WHEN** the table test walks rejected, owed, reported and ruled returns on shipped, completed, released and cancelled orders, with no hold, an unconfirmed, a confirmed, a ruled one and one that staff closed, before and after each limit
- **THEN** each gives the answer of the table of the design
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_test.go` `TestWhenAReturnCanBeDisputed`

#### Scenario: Dispute right: A claim that held all goods gives seven more days

- **GIVEN** a completed order with its window over, a return rejected on day 0 and a claim without goods for everything, asked on day 1
- **WHEN** the seller rejects that claim on day 9
- **THEN** DISPUTE is not offered for the return and a hold is refused until then, both work until day 16 and not after it, and the order is released with the first run after day 16
- **AND** a return whose dispute was lost before gets no more time
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_units_pg_test.go` `TestAClaimThatHeldAllGoodsGivesSevenMoreDays`

#### Scenario: Dispute right: A closed hold that held all goods gives seven more days

- **WHEN** staff close a hold without a dispute that held all the goods of the order, and in another case one that held a part
- **THEN** the other rejected return has 7 days from the close in the first case, and its time stays as it was in the second
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_contract_test.go` `TestHoldContract_Postgres`

#### Scenario: Dispute right: A lost dispute that held all goods gives seven more days

- **GIVEN** a completed order with its window over and two rejected returns, each for everything, and a confirmed dispute about one of them
- **WHEN** that dispute ends for the seller, or staff reject it, 16 days after the rejections
- **THEN** DISPUTE is offered for the other return for 7 days from that end and not after, and the order is released with the first run after them
- **AND** a return that already has longer to be disputed keeps that time
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestALostDisputeThatHeldAllGoodsGivesSevenMoreDays`; `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestALostDisputeNeverShortensALongerTime`; `contexts/ordering/order/internal/store/fake/dispute_test.go` `TestALostDisputeNeverShortensALongerTimeInTheFake`

#### Scenario: Dispute right: Two lost disputes do not prolong each other

- **WHEN** the disputes about two rejected returns, each for everything, are lost one after the other
- **THEN** the second loss gives the first return no time, and neither can be disputed again
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_contract_test.go` `TestHoldContract_Postgres`

#### Scenario: Dispute right: A rejection that cannot be disputed names no date

- **WHEN** a return is rejected for which nothing would be left even alone, and another is rejected while a hold of a different return has all the goods
- **THEN** the first has no deadline in the list and in `ReturnChanged`, and the second has none in the list and keeps it in the event
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/dispute_date_pg_test.go` `TestARejectionThatCannotBeDisputedNamesNoDate`

#### Scenario: Dispute right: A claim that held a part gives no time

- **WHEN** the claim without goods held only a part of the goods, or ends with a refund
- **THEN** the 7 days of the rejected return stay as they were
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_units_pg_test.go` `TestAClaimThatHeldAPartGivesNoTime`

#### Scenario: Dispute right: A lost dispute is not repeated

- **WHEN** a dispute about a rejection ends for the seller on day 3, and another is rejected by staff on day 3
- **THEN** neither return offers DISPUTE again, its deadline is empty, and a new hold fails with `DISPUTE_NOT_ALLOWED`
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestALostDisputeIsNotRepeated`

#### Scenario: Dispute right: A later report can be disputed again

- **GIVEN** owed cash whose dispute staff rejected
- **WHEN** the seller reports the cash as paid
- **THEN** DISPUTE is offered for 7 days
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestALaterReportCanBeDisputedAgain`

#### Scenario: Dispute right: Owed cash can be disputed again

- **WHEN** staff reject a dispute about owed cash on day 10, and the seller stays silent
- **THEN** DISPUTE is not offered and a hold is refused until day 13, which is the deadline of the stage, and both work from then on
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_ruling_pg_test.go` `TestOwedCashCanBeDisputedAgainAfterThreeDays`

#### Scenario: Dispute right: A report during the dispute keeps its seven days

- **GIVEN** owed cash that the buyer disputed on day 3 and that the seller reported as paid on day 5
- **WHEN** staff reject the dispute on day 15, and the sweep runs on day 16 and on day 23
- **THEN** the cash stays SELLER_SAYS_PAID with the deadline day 22, told by one `UndoProgressed` with the actor DISPUTE, DISPUTE is offered until then, and the sweep ends it on day 23 only
- **AND** the order is not released before day 22, and cash that was reported before the try is CASH_DONE at once
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_ruling_pg_test.go` `TestAReportDuringTheDisputeKeepsItsSevenDays`

#### Scenario: Dispute right: The time of a failed try is given back

- **WHEN** a buyer tries 5 days after a rejection, staff close the hold on day 9 without a dispute, and the order is completed with its window over
- **THEN** DISPUTE is offered until day 11 and not after it, and the order is released with the first run after day 11
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestTheTimeOfAFailedTryIsGivenBack`

#### Scenario: Dispute right: Time that was given back ends with the state

- **GIVEN** reported cash with time given back
- **WHEN** the buyer confirms the cash on the next day
- **THEN** DISPUTE is not offered, and the order can be released at once
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestTimeGivenBackEndsWithTheState`

### Requirement: The announcement of a dispute confirms its hold

On `DisputeChanged` with the status OPEN or INVESTIGATING `order` SHALL find the open hold by the return, write the dispute id and the version of the event into it and confirm it. Only then the stage SHALL become IN_DISPUTE, told by one `ReturnChanged` for a claim without an undo and one `UndoProgressed` for cash, with the buyer as the actor. Without an open hold it SHALL open a confirmed one, also when staff had closed it, but only for a rejected claim and for cash in SELLER_OWES or SELLER_SAYS_PAID of an order that is not cancelled, and SHALL calculate anew what it reserves. An event whose version the hold of its dispute already has SHALL change nothing, and neither SHALL one of a dispute that has ended, whatever its version is. It SHALL need no audit. An event whose `dispute_id` stands for a hold of another return SHALL be a permanent error.

#### Scenario: Dispute hold: The announcement shows the dispute

- **WHEN** a rejected return and a reported cash are held, and then their disputes are announced
- **THEN** the stages stay RETURN_REJECTED and SELLER_SAYS_PAID until the announcement and are IN_DISPUTE after it, and the outbox holds one `ReturnChanged` with the id `return-disputed:<return_id>:<dispute_id>:opened` and one `UndoProgressed`, each with the stage before
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestTheAnnouncementShowsTheDispute`

#### Scenario: Dispute hold: The stored dispute wins over the last try

- **WHEN** two tries hold with d1 and then d2, and the dispute that was stored is d1
- **THEN** the announcement of d1 confirms the hold, which then names d1, and the ruling of d1 closes it
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestTheStoredDisputeWinsOverTheLastTry`

#### Scenario: Dispute hold: A late announcement opens the hold again

- **WHEN** staff closed the hold, and the announcement arrives one hour later, once alone and once after a further try of the buyer
- **THEN** one confirmed hold names the announced dispute, no second open hold exists, and the time given back is empty
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestALateAnnouncementOpensTheHoldAgain`

#### Scenario: Dispute hold: A repeated announcement holds nothing

- **WHEN** OPEN arrives again after the ruling of its dispute, while a later dispute about the same return has an unconfirmed hold
- **THEN** the later hold keeps its dispute id and stays unconfirmed, and no event is written
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestARepeatedAnnouncementHoldsNothing`

#### Scenario: Dispute hold: The announcement waits for nobody

- **WHEN** `audit` is down and OPEN arrives
- **THEN** the hold is confirmed and the event is marked as processed
- **VERIFIED BY**: `contexts/ordering/order/internal/events/dispute_test.go` `TestAnAnnouncementNeedsNoAudit`

### Requirement: The end of a dispute is written on its hold whatever closed it

A ruling and a rejected dispute SHALL each be written once on the row of their dispute, in the transaction that applies them. A hold that the confirmation of the cash had closed SHALL keep its reason and take the version. One that staff had closed SHALL take the reason of the ruling and lose the note of staff, and a later unconfirmed hold of the return SHALL go. An open hold of the return SHALL take the dispute id and be closed. Without any of them a closed hold SHALL be written. Time that was given back SHALL end for every hold of the return, except for a report that came after the last try.

#### Scenario: Dispute hold: A ruling ends a hold that staff closed

- **WHEN** staff closed an unconfirmed hold with a note and its dispute is then ruled for the buyer, for the seller or rejected without an announcement before it, and in another case the buyer confirmed the cash after the close and the announcement came late
- **THEN** each ruling is applied at the first attempt, the row has its reason and version and no note, no second row exists, and a ruling of another order behind it is applied
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_ruling_pg_test.go` `TestARulingEndsAHoldThatStaffClosed`

#### Scenario: Dispute hold: A ruling after the confirmed cash keeps the reason

- **WHEN** the buyer confirmed the cash during the dispute, and staff then reject the dispute
- **THEN** the hold keeps the reason `cash_confirmed` and has the version of the rejection, the cash stays CASH_DONE, and no event is written
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_ruling_pg_test.go` `TestARulingAfterTheConfirmedCashKeepsTheReason`

### Requirement: Staff end a hold for which no dispute exists

`OrderService.CloseDisputeHold` SHALL be open to a principal of type user with `dispute.decide` only. It SHALL close a hold that no dispute has confirmed and that was opened 24 hours ago or more, with a reason code and a note of at most 500 characters that OTHER requires, audited first as `return.dispute_hold_close` with the return as the target and exactly `order_id`, `dispute_id` and `reason` as metadata. Every other hold, and a return without one, SHALL fail with `FAILED_PRECONDITION`, reason `DISPUTE_HOLD_NOT_CLOSABLE`; an unknown return with `NOT_FOUND`. It SHALL write no event. CLOSE_DISPUTE_HOLD SHALL be offered exactly when the call is accepted.

#### Scenario: Dispute hold: Staff close a hold without a dispute

- **WHEN** a member with `dispute.decide` closes an unconfirmed hold that is 24 hours old, one of 23 hours, a confirmed one of 30 days, and a return without a hold
- **THEN** the first is closed with the note, and the others fail with `DISPUTE_HOLD_NOT_CLOSABLE` and keep their state
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/dispute_hold_pg_test.go` `TestStaffCloseAHoldWithoutADispute`

#### Scenario: Dispute hold: The close is audited first

- **WHEN** the close is asked for, then once while `audit` is down, then with a blank note and with one of 501 characters
- **THEN** the first has one audit entry without the note, the second is `UNAVAILABLE`, the last two are `INVALID_ARGUMENT`, and the last three leave the hold open
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/dispute_hold_pg_test.go` `TestTheCloseOfAHoldIsAuditedFirst`

#### Scenario: Dispute hold: Nobody else closes it

- **WHEN** a visitor, the buyer, the seller, a member with `dispute.view` and `return.decide`, and a service with `dispute.decide` call it
- **THEN** the visitor gets `UNAUTHENTICATED`, the others `PERMISSION_DENIED`, and nothing is audited
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/dispute_hold_test.go` `TestNobodyElseClosesAHold`

### Requirement: An old or unconfirmed hold is counted

`order` SHALL export the gauge `order.dispute_holds` with the state `old` for the open holds that were opened more than 5 days ago, whether confirmed or not, and the state `unconfirmed` for those that no dispute has confirmed for 24 hours, and SHALL write 0 for a state without one. The limits SHALL be the constants that the staff queue uses. The alerts DisputeTooOld and DisputeHoldUnconfirmed read it.

#### Scenario: Dispute hold: The gauge and the queue use the same limits

- **WHEN** holds were opened 23 hours, 25 hours, 4 days and 6 days ago, the third and the fourth confirmed, and another of 9 days is closed
- **THEN** `old` is 1, `unconfirmed` is 1, and exactly the second and the fourth are late in the queue
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_metrics_test.go` `TestTheGaugeAndTheQueueOfDisputesUseTheSameLimits`

#### Scenario: Dispute hold: The gauge writes a zero

- **WHEN** no hold is open, and then the read of the database fails
- **THEN** both states are exported as 0, and after the failure neither is exported and one WARN line says so
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_metrics_test.go` `TestTheGaugeOfDisputesWritesAZero`
