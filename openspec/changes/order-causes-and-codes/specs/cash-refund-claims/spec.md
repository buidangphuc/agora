## MODIFIED Requirements

### Requirement: The cash of a decided return is followed until it is settled

The money part of an undo with channel SELLER_CASH SHALL start in SELLER_OWES, or in SELLER_OWES_RULED when a ruling for the buyer wrote the undo, or in NOTHING_TO_SEND when it is 0. `ReportCashPaid` by the seller SHALL move SELLER_OWES and SELLER_OWES_RULED to SELLER_SAYS_PAID. `ConfirmCashReceived` by the buyer SHALL move every open state to CASH_DONE. `CloseCashClaim` by staff with `return.decide` SHALL move SELLER_OWES and SELLER_OWES_RULED to CASH_CLOSED with a reason code and a note of at most 500 characters that OTHER requires, and SHALL be audited first as `return.cash_close`. The sweep SHALL move SELLER_SAYS_PAID to CASH_DONE after 7 days, but not while a hold of the return is open and not before the time that a closed hold gave the buyer. While a hold is open, `CloseCashClaim` SHALL be refused, the seller SHALL still be able to report the cash, and a confirmation of the buyer SHALL end the cash and close the hold. A ruling SHALL move the cash as `order-dispute-refund` says. Each move SHALL be made under the lock of the order row.

#### Scenario: Cash refund: The seller reports and the buyer confirms

- **WHEN** the seller of a decided cash return reports the cash as paid and the buyer confirms it
- **THEN** the return reads SELLER_SAYS_PAID and then CASH_DONE, and one `UndoProgressed` for each of the two moves exists, with the cash and the xu of the undo
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cash_claim_test.go` `TestTheSellerReportsAndTheBuyerConfirms`

#### Scenario: Cash refund: A report without an answer ends after 7 days

- **WHEN** the sweep runs 6 days and 8 days after the report
- **THEN** the state is SELLER_SAYS_PAID and then CASH_DONE
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cash_claim_test.go` `TestAReportWithoutAnAnswerEndsAfterSevenDays`

#### Scenario: Cash refund: A ruled cash is ended only by the buyer or staff
- **WHEN** the sweep runs a year later over an undo in SELLER_OWES_RULED that the seller did not report
- **THEN** the state stays SELLER_OWES_RULED until the seller reports, the buyer confirms or staff close it
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cash_claim_test.go` `TestARuledCashIsEndedOnlyByTheBuyerOrStaff`

#### Scenario: A report of ruled cash ends after 7 days
- **WHEN** the seller reports ruled cash and the buyer does not answer for 8 days
- **THEN** the state is CASH_DONE
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cash_claim_test.go` `TestAReportOfARuledCashEndsAfterSevenDays`

#### Scenario: A report after a ruling
- **WHEN** the seller reports the cash of an undo in SELLER_OWES_RULED as paid, and the buyer confirms
- **THEN** the money effects are those of the same report before a ruling
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cash_claim_ruled_pg_test.go` `TestACashReportAfterARulingMovesTheSameMoney`

#### Scenario: Cash refund: A second click changes nothing

- **WHEN** the seller reports twice and the buyer confirms twice, each at the same time
- **THEN** every call succeeds, and one `UndoProgressed` per state exists
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cash_claim_test.go` `TestASecondClickChangesNothing`

#### Scenario: Cash refund: Nobody moves the cash of somebody else

- **WHEN** the buyer or another seller reports the cash, the seller or another buyer confirms it, and a caller without `return.decide` closes it
- **THEN** each call fails with `PERMISSION_DENIED`, a visitor gets `UNAUTHENTICATED`, and the state does not change
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cash_claim_test.go` `TestNobodyMovesTheCashOfSomebodyElse`

#### Scenario: Cash refund: A close is audited first

- **WHEN** staff close an owed cash with a note, then another while `audit` is down, then one with a note of 501 characters
- **THEN** the first is CASH_CLOSED after one audit entry without the note, the second fails with `UNAVAILABLE`, the third with `INVALID_ARGUMENT`, and both keep their state
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cash_claim_test.go` `TestACashCloseIsAuditedFirst`

#### Scenario: Cash refund: A return paid online has no cash to report

- **WHEN** the seller reports, the buyer confirms and staff close the cash of a return paid online, and of one that is not decided
- **THEN** each call fails with `RETURN_STATUS_NOT_ALLOWED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cash_claim_test.go` `TestAReturnPaidOnlineHasNoCashToReport`

#### Scenario: Dispute hold: The seven days stand still

- **WHEN** 100 reported cash claims are held for 8 days and one further claim without a hold is 8 days old, and the sweep runs once with a batch of 100
- **THEN** the one without a hold is CASH_DONE and the 100 are still SELLER_SAYS_PAID
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestHeldCashDoesNotStarveTheSweep`

#### Scenario: Dispute hold: A dispute between list and move wins

- **WHEN** the sweep has listed a reported cash and the hold is opened before the sweep moves it
- **THEN** the cash stays SELLER_SAYS_PAID
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestTheSweepChecksTheHoldAgain`

#### Scenario: Dispute hold: The buyer confirms during the dispute

- **WHEN** the buyer confirms cash with a confirmed hold, and staff rule for him afterwards
- **THEN** the cash is CASH_DONE, the hold is closed, the order can be released, one `UndoProgressed` has the stage before IN_DISPUTE and the actor BUYER, and the ruling changes nothing
- **VERIFIED BY**: `contexts/ordering/order/internal/store/dispute_hold_pg_test.go` `TestTheBuyerConfirmsDuringTheDispute`

#### Scenario: Dispute hold: The seller reports during the dispute

- **WHEN** the seller reports owed cash with a confirmed hold, and staff close another one
- **THEN** the first is SELLER_SAYS_PAID, its stage stays IN_DISPUTE with `cash_reported`, and no event is written; the close fails with `RETURN_STATUS_NOT_ALLOWED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/dispute_hold_pg_test.go` `TestTheSellerReportsDuringTheDispute`

## ADDED Requirements

### Requirement: Staff close with a reason code

`CloseCashClaim` and `CloseDisputeHold` SHALL take a `CaseCloseReason` other than UNSPECIFIED; the note is optional, required for OTHER, and at most 500 characters.

#### Scenario: A close without a reason
- **WHEN** staff close a cash claim or a dispute hold without a reason, or with OTHER and no note
- **THEN** the call is refused and nothing changes
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/close_reason_test.go` `TestAStaffCloseNeedsAReason`
