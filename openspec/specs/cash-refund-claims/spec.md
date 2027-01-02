# cash-refund-claims Specification

## Purpose
Says who owes the cash of a decided cash-on-delivery return, how the seller reports it, the buyer confirms it and staff close it, and how long it holds the order.

## Requirements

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

### Requirement: Open cash keeps the money of the order and the right to dispute

While an undo of an order is in SELLER_OWES, SELLER_SAYS_PAID or SELLER_OWES_RULED, `order` SHALL NOT write `OrderReturnsClosed` for it while the order is COMPLETED. A CANCELLED order is released without regard to it (`order-receipt-completion`). The buyer SHALL be able to dispute the return from 3 days after the approval in SELLER_OWES, again from 3 days after each rejected dispute, and once for each report for 7 days in SELLER_SAYS_PAID (`dispute-holds`).

#### Scenario: Cash refund: A silent seller can be disputed and is not paid out

- **GIVEN** a completed cash-on-delivery order with xu whose approved return the seller ignores
- **WHEN** the sweep decides the refund after its deadline and runs again 30 days later
- **THEN** the return allows DISPUTE from the third day after the approval, and no `OrderReturnsClosed` exists for the order
- **AND** the event is written with the first run after the buyer confirmed the cash
- **VERIFIED BY**: `contexts/ordering/order/internal/order/cash_claim_test.go` `TestASilentSellerCanBeDisputedAndIsNotPaidOut`

#### Scenario: Cash refund: The seller cannot open the dispute

- **WHEN** a caller who is not the buyer of the order calls `CreateDispute` for a return with owed cash
- **THEN** permission is denied as today with `NOT_FOUND`, and the state of the cash does not change
- **VERIFIED BY**: `contexts/community/engagement/internal/rpc/disputes_escalation_test.go` `TestCreateDisputeReturnForeignOrderNoReturnRead`

### Requirement: The three apps show the cash and its next step

The returns tab of buyer and seller and the queues of staff SHALL show the stage of the cash in the words of the web contract. "Đã trả", "Đã nhận tiền" and "Đóng khoản tiền mặt" SHALL be offered exactly when the answer of `order` allows the act, each behind a confirmation; closing SHALL need a note. A refused or failed call SHALL show an error and keep the state of the server.

#### Scenario: Cash refund: Each reader gets one next step

- **WHEN** the returns tab of the seller, the one of the buyer and the staff queue are rendered for each of the five cash states
- **THEN** each shows its text, and the button only in the states above
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerReturns.test.tsx` `offers to report the cash only while it is owed`, `apps/buyer/src/features/order/UndoSection.test.tsx` `offers to confirm the cash while it is open`, `apps/admin/src/features/orders/ReturnQueueView.test.tsx` `offers to close the cash only while it is owed`

#### Scenario: Cash refund: A refused step shows the error

- **WHEN** the gateway answers the report, the confirmation or the close with `RETURN_STATUS_NOT_ALLOWED` or permission denied
- **THEN** the app shows the matching text without the words of the server, and the state is read again
- **VERIFIED BY**: `apps/seller/src/features/seller/returnActions.test.ts` `maps a refused cash report`, `apps/buyer/src/features/order/returns.actions.test.ts` `maps a refused cash confirmation`, `apps/admin/src/features/orders/actions.test.ts` `maps a refused cash close`

#### Scenario: Cash refund: The seller pays and the buyer confirms

- **WHEN** a buyer returns part of a cash-on-delivery order, the seller approves it, refunds it and clicks "Đã trả", and the buyer clicks "Đã nhận tiền"
- **THEN** both read "Đã xong" after a reload, and neither page has a button left for this return
- **VERIFIED BY**: `e2e/tests/e2e/features/order/cash_refund.feature` `Cash refund: The seller pays and the buyer confirms`

### Requirement: Staff close with a reason code

`CloseCashClaim` and `CloseDisputeHold` SHALL take a `CaseCloseReason` other than UNSPECIFIED; the note is optional, required for OTHER, and at most 500 characters.

#### Scenario: A close without a reason
- **WHEN** staff close a cash claim or a dispute hold without a reason, or with OTHER and no note
- **THEN** the call is refused and nothing changes
- **VERIFIED BY**: `contexts/ordering/order/internal/rpc/close_reason_test.go` `TestAStaffCloseNeedsAReason`
