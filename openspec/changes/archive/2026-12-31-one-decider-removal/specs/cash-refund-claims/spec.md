## MODIFIED Requirements

### Requirement: The cash of a decided return is followed until it is settled

The money part of an undo with channel SELLER_CASH SHALL start in SELLER_OWES, or in SELLER_OWES_RULED when a ruling for the buyer wrote the undo, or in NOTHING_TO_SEND when it is 0. `ReportCashPaid` by the seller SHALL move SELLER_OWES to SELLER_SAYS_PAID. `ConfirmCashReceived` by the buyer SHALL move every open state to CASH_DONE. `CloseCashClaim` by staff with `return.decide` SHALL move SELLER_OWES and SELLER_OWES_RULED to CASH_CLOSED with a note of 1 to 500 characters, and SHALL be audited first as `return.cash_close`. The sweep SHALL move SELLER_SAYS_PAID to CASH_DONE after 7 days. Each move SHALL be made under the lock of the order row.

#### Scenario: Cash refund: The seller reports and the buyer confirms

- **WHEN** the seller of a decided cash return reports the cash as paid and the buyer confirms it
- **THEN** the return reads SELLER_SAYS_PAID and then CASH_DONE, and one `UndoProgressed` for each of the two moves exists, with the cash and the xu of the undo
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cash_claim_test.go` `TestTheSellerReportsAndTheBuyerConfirms`

#### Scenario: Cash refund: A report without an answer ends after 7 days

- **WHEN** the sweep runs 6 days and 8 days after the report
- **THEN** the state is SELLER_SAYS_PAID and then CASH_DONE
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cash_claim_test.go` `TestAReportWithoutAnAnswerEndsAfterSevenDays`

#### Scenario: Cash refund: A ruled cash is ended only by the buyer or staff

- **WHEN** the seller reports the cash of an undo in SELLER_OWES_RULED as paid and the sweep runs a year later
- **THEN** the report fails with `RETURN_STATUS_NOT_ALLOWED` and the state stays SELLER_OWES_RULED until the buyer confirms or staff close it
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cash_claim_test.go` `TestARuledCashIsEndedOnlyByTheBuyerOrStaff`

#### Scenario: Cash refund: A second click changes nothing

- **WHEN** the seller reports twice and the buyer confirms twice, each at the same time
- **THEN** every call succeeds, and one `UndoProgressed` per state exists
- **VERIFIED BY**: `contexts/ordering/order/internal/store/cash_claim_test.go` `TestASecondClickChangesNothing`

#### Scenario: Cash refund: Nobody moves the cash of somebody else

- **WHEN** the buyer or another seller reports the cash, the seller or another buyer confirms it, and a caller without `return.decide` closes it
- **THEN** each call fails with `PERMISSION_DENIED`, a visitor gets `UNAUTHENTICATED`, and the state does not change
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cash_claim_test.go` `TestNobodyMovesTheCashOfSomebodyElse`

#### Scenario: Cash refund: A close is audited first

- **WHEN** staff close an owed cash with a note, then another while `audit` is down, then one without a note
- **THEN** the first is CASH_CLOSED after one audit entry without the note, the second fails with `UNAVAILABLE`, the third with `INVALID_ARGUMENT`, and both keep their state
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cash_claim_test.go` `TestACashCloseIsAuditedFirst`

#### Scenario: Cash refund: A return paid online has no cash to report

- **WHEN** the seller reports, the buyer confirms and staff close the cash of a return paid online, and of one that is not decided
- **THEN** each call fails with `RETURN_STATUS_NOT_ALLOWED`
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/cash_claim_test.go` `TestAReturnPaidOnlineHasNoCashToReport`
