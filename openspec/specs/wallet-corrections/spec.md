# wallet-corrections Specification

## Purpose
How staff correct the wallet of a seller: a wrong booking, a repaid debt and a debt that Agora gives up. Each correction is one balanced batch, booked once, on the balance that staff saw, never by the seller himself, and audited first. It also covers how a wallet below zero becomes a debt with a cause, how the nightly comparison proposes amounts and leaves out what was corrected, and when a seller is told.

## Requirements

### Requirement: Staff correct a wallet with one balanced batch

`CreateAdjustment` SHALL store one correction and write one batch `adjustment:<id>` in one transaction. WRONG_BOOKING SHALL move the amount between the seller and ADJUSTMENT in either direction. DEBT_REPAID SHALL give it to the seller from BANK, and DEBT_WRITTEN_OFF from ADJUSTMENT, both above 0 only. A correction SHALL have no typed note. A wrong booking SHALL name exactly one target: a batch that has an entry of this seller, or an unresolved item of the nightly comparison that two runs confirmed and whose order or payout is his by a batch, a cash sale, a release or an undo. The correction SHALL take its order from the target, so that it is held and released with that order. A correction above 0 for a wrong booking SHALL be refused when the account of the seller is erased. A missing booking that its event would still write SHALL be refused with `ADJUSTMENT_BOOKING_MISSING`: an item of `settlement_entry` without the batch of the sale, of `cod_share` without the cash sale, and of `undo_batch` whose undo is not BOOKED. A wrong booking above 0 that names the batch of a payout SHALL be refused with `ADJUSTMENT_PAYOUT_OPEN` while this payout is PENDING or PROCESSING and the batch has its seller and its amount. A refused correction SHALL write nothing.

#### Scenario: Wallet corrections: Each reason has its accounts

- **WHEN** a sale of 475000 is corrected by -495000, 5000 of the debt are repaid and 15000 are written off
- **THEN** three batches stand in the ledger, SELLER -495000 with ADJUSTMENT +495000 and the order of the sale, SELLER +5000 with BANK -5000, SELLER +15000 with ADJUSTMENT -15000, the first row names its batch and the two others the debt, and the balance is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestACorrectionIsOneBalancedBatch`, `contexts/payment/payment/internal/store/adjustment_test.go` `TestEveryReasonHasItsKind`, `contexts/payment/payment/internal/store/adjustment_cases_pg_test.go` `TestEachReasonHasItsAccounts`

#### Scenario: Wallet corrections: A target of nobody or of another seller is refused

- **WHEN** a correction names an unknown batch, a batch of another seller, the batch of an unclaimed payout, an item that is resolved, one that only one run has seen, and an item of an order of another seller
- **THEN** each is refused with `ADJUSTMENT_TARGET_UNKNOWN`, and no row, batch or event is written
- **VERIFIED BY**: `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestOnlyAKnownTargetOfTheSellerIsCorrected`

#### Scenario: Wallet corrections: The right debit of an open payout is not given back

- **WHEN** a payout of 200000 that is PENDING, and then PROCESSING, has the right batch, and a wrong booking above 0 names this batch, then one of -1000, and the batches of two other payouts of 200000, one in each state, are 220000 and each is corrected by +20000
- **THEN** the amounts above 0 for the right batch are refused with `ADJUSTMENT_PAYOUT_OPEN` in both states and write nothing, and -1000 and both corrections of a wrong batch are booked
- **VERIFIED BY**: `contexts/payment/payment/internal/store/adjustment_cases_pg_test.go` `TestARightDebitOfAnOpenPayoutIsNotGivenBack`

#### Scenario: Wallet corrections: A missing booking is not corrected

- **WHEN** a correction names the confirmed item of a paid order without its sale, of a completed cash order without its cash sale, and of an undo that is refused, and then of a booked undo without its compensation
- **THEN** the first three are refused with `ADJUSTMENT_BOOKING_MISSING`, and the last one is booked
- **VERIFIED BY**: `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestAMissingBookingIsNotCorrected`

#### Scenario: Wallet corrections: A sale for the wrong seller takes two corrections

- **WHEN** the sale of 475000 of an order of seller B was booked for seller A, the order is released for B, and staff correct B by +475000 through the item and then A by -475000 through the batch of the sale
- **THEN** both are booked with the order, B has 475000 and A has 0, and neither the release nor the corrections write ORDER_RELEASED
- **VERIFIED BY**: `contexts/payment/payment/internal/store/adjustment_cases_pg_test.go` `TestASaleForTheWrongSellerTakesTwoCorrections`

#### Scenario: Wallet corrections: A correction is held with its order

- **WHEN** a sale that can still be returned is corrected by +1000, and the order is released afterwards
- **THEN** the withdrawable amount is unchanged by the correction and has the 1000 after the release
- **VERIFIED BY**: `contexts/payment/payment/internal/store/adjustment_cases_pg_test.go` `TestACorrectionIsHeldWithItsOrder`

#### Scenario: Wallet corrections: An erased seller gets no money

- **WHEN** the wallet of an erased seller is corrected by +1000 and by -1000
- **THEN** the first is refused with `ADJUSTMENT_SELLER_ERASED`, the second is booked, and no event is written
- **VERIFIED BY**: `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestAnErasedSellerAndHisCorrections`

#### Scenario: Wallet corrections: A failed event leaves nothing

- **WHEN** the event of a correction cannot be stored
- **THEN** the call fails, and no row, item, batch or debt is stored
- **VERIFIED BY**: `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestAFailedOutboxWriteKeepsNothing`

### Requirement: A correction is booked once

A correction SHALL have an idempotency key of 1 to 64 characters. A repeat with the same seller, amount, reason, target and further items SHALL answer the first correction with `already_booked` and the items that it settled, before any other check of the books, and SHALL write nothing. The same key with other content or for another seller SHALL be refused with `ADJUSTMENT_KEY_TAKEN`. Whatever the key, a seller's batch SHALL be corrected once, also when a correction of this seller stored the item that it explains, and an item once while its two texts are the stored ones. An item SHALL NOT be the target while a correction of this seller on its order or payout is newer than the last comparison. Otherwise it is `ADJUSTMENT_ALREADY_MADE`. An item of `order_zero` is never stored, and SHALL be refused with `ADJUSTMENT_OTHER_ITEM_OPEN` while an item of `settlement_entry`, `cod_share` or `undo_batch` of the same order is unresolved, not settled and not known to lack 0. A correction is changed through its own batch.

#### Scenario: Wallet corrections: A repeat books nothing

- **WHEN** a write-off of the whole debt is sent eight times at once and again after the debt is closed, then with another amount, a wrong booking with a further item is repeated as it was and with another list of further items, and a key is used for two sellers at the same time
- **THEN** one batch and one event exist, every equal call has the same answer with the same settled items, the others are refused with `ADJUSTMENT_KEY_TAKEN`, and of the two sellers one is booked
- **VERIFIED BY**: `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestACorrectionIsBookedOnce`, `contexts/payment/payment/internal/store/adjustment_cases_pg_test.go` `TestARepeatedWriteOffBooksNothing`, `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestWhatACorrectionSettles`, `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestTwoCorrectionsAtOnce`

#### Scenario: Wallet corrections: Two members correct one item

- **WHEN** two members correct the same open item of a seller at the same time with two keys
- **THEN** one correction is booked and the other is refused with `ADJUSTMENT_ALREADY_MADE`
- **VERIFIED BY**: `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestTwoCorrectionsAtOnce`, `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestEachThingIsCorrectedOnce`

#### Scenario: Wallet corrections: Two members correct one line

- **WHEN** two members correct the same sale by -1000 at the same time with two keys, a third one corrects it through its item, and the batch of the first correction is then corrected by +400, twice
- **THEN** one correction of the sale is booked and the two others are refused with `ADJUSTMENT_ALREADY_MADE`, and of the last two one is booked
- **VERIFIED BY**: `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestTwoCorrectionsAtOnce`, `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestEachThingIsCorrectedOnce`

#### Scenario: Wallet corrections: An item waits for the next comparison

- **WHEN** an order has two confirmed items of two undos, 10000 and 500 too low, staff correct the first by +10000, and the second is named before and after the next comparison
- **THEN** it is refused with `ADJUSTMENT_ALREADY_MADE` before, and booked after
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/wallet_test.go` `TestAnItemWaitsForTheNextComparison`

#### Scenario: Wallet corrections: A line that was corrected before its item is not booked twice

- **WHEN** the sale of an order is 1000 too high, no run has seen it, staff correct its line by -1000, the comparison runs twice, and the item is then named with -1000; and in another case the line is corrected by -900, the comparison runs twice, and the item is named twice with what it proposes
- **THEN** in the first case no run reports the sale, the list is empty and the item is refused with `ADJUSTMENT_TARGET_UNKNOWN`; in the second the item proposes -100, which is booked once and then refused with `ADJUSTMENT_ALREADY_MADE`; and both sellers have 475000
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/wallet_test.go` `TestALineCorrectedBeforeItsItemIsNotBookedTwice`

#### Scenario: Wallet corrections: One fault of an undo is not booked through the order too

- **WHEN** an order that was undone as a whole leaves its seller 1 dong by a wrong undo, both `undo_batch` and `order_zero` are confirmed, and staff name `order_zero` with -1, with and without the undo as a further item, then the undo with -1, and after the next run the undo and the order again
- **THEN** the order is refused with `ADJUSTMENT_OTHER_ITEM_OPEN` both times and writes nothing, the undo is booked once, after the run neither item is open and both calls are refused with `ADJUSTMENT_TARGET_UNKNOWN`, and the seller has 0
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/wallet_test.go` `TestOneFaultIsNotBookedThroughTheOrderToo`

### Requirement: A write-off never exceeds the debt, and a repayment goes into the wallet

DEBT_WRITTEN_OFF SHALL be compared with the debt in the ledger under the lock of the seller. An amount above it, or a seller without a debt, SHALL be refused with `ADJUSTMENT_ABOVE_DEBT`. DEBT_REPAID SHALL be booked with any amount above 0, with or without an open debt: what is above the debt, or comes after sales covered it, SHALL stay in the wallet. It SHALL name the debt when one is open. Only for an erased seller SHALL a repayment above the debt be refused, with `ADJUSTMENT_SELLER_ERASED`. When the row of the debt is missing, the call SHALL open it first, without an event. A write-off SHALL be refused with `ADJUSTMENT_PAYOUT_OPEN` while a payout of the seller is PENDING or PROCESSING; a repayment SHALL NOT.

#### Scenario: Wallet corrections: More than the debt is not written off

- **WHEN** a seller owes 20000 and 20001 are written off, then a sale of 30000 comes in and 20000 are written off
- **THEN** both are refused with `ADJUSTMENT_ABOVE_DEBT`, and the balance is 10000
- **VERIFIED BY**: `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestARepaymentAndAWriteOff`

#### Scenario: Wallet corrections: What is paid above the debt stays in the wallet

- **WHEN** a seller who owes 20000 repays 30000, another one repays 20000 after a sale of 30000 covered his debt of 20000, and an erased seller who owes 20000 repays 20001 and then 20000
- **THEN** the first has 10000 and one event DEBT_CLOSED, the second has 30000, a repayment without a debt and one event CORRECTED, and of the third only the second call is booked, the first is `ADJUSTMENT_SELLER_ERASED`
- **VERIFIED BY**: `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestARepaymentAndAWriteOff`, `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestAnErasedSellerAndHisCorrections`

#### Scenario: Wallet corrections: A write-off waits for the payouts

- **WHEN** a seller with a payout of 475000 that is PENDING, and then PROCESSING, owes 475000 after a refund, and the debt is written off, and 1000 are repaid
- **THEN** the write-off is refused with `ADJUSTMENT_PAYOUT_OPEN` in both states, the repayment is booked, and once the payout has come back the debt is closed and a write-off is refused with `ADJUSTMENT_ABOVE_DEBT`
- **VERIFIED BY**: `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestTheBalanceThatStaffSawIsTheLastCheck`, `contexts/payment/payment/internal/store/adjustment_cases_pg_test.go` `TestAWriteOffWaitsForThePayouts`

#### Scenario: Wallet corrections: A debt without a row is repaid

- **WHEN** a seller is at -2000 without an open debt, 2001 are written off, and he then repays 500 and 1600
- **THEN** the write-off is refused and stores no debt, the first repayment opens the debt with the newest batch that took from him and tells CORRECTED, and the second closes it with DEBT_CLOSED and leaves 100 in the wallet
- **VERIFIED BY**: `contexts/payment/payment/internal/store/adjustment_cases_pg_test.go` `TestADebtWithoutARowIsRepaid`

### Requirement: A correction is booked only on the balance that staff saw

`CreateAdjustmentRequest` SHALL carry the wallet balance that the page showed, for each of the three reasons. Under the lock of the seller, after the answer to a repeated key and before anything is written, another balance SHALL be refused with `ADJUSTMENT_BALANCE_CHANGED`. A target that is unknown or was corrected before, a missing booking, a wrong booking above 0 for an erased seller and an open payout SHALL be refused with their own reason first. The balance SHALL NOT be stored. The call SHALL NOT know whether two repayments are the same transfer: with the new balance both are booked, and the list of corrections is the only sign.

#### Scenario: Wallet corrections: Two members book one transfer

- **WHEN** a seller owes 20000, two members send a repayment of 10000 at the same time with two keys and the expected balance -20000, and the one who was refused sends it again with -10000
- **THEN** one is booked and the other is refused with `ADJUSTMENT_BALANCE_CHANGED`, the last one is booked and the balance is 0, and the list has two repayments of 10000
- **VERIFIED BY**: `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestTwoCorrectionsAtOnce`

#### Scenario: Wallet corrections: A changed balance stops every reason

- **WHEN** a sale leaves 5000 to a seller at -20000 after his page was read, and a wrong booking, a repayment and a write-off are sent with -20000, then the write-off of 15000 with -15000, the same call again, and a correction of a seller at 0 with the expected balance 0
- **THEN** the first three are refused with `ADJUSTMENT_BALANCE_CHANGED` and write no row, batch, debt or event, the write-off is booked, its repeat answers it with `already_booked` although the balance is now 0, and the last one is booked
- **VERIFIED BY**: `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestTheBalanceThatStaffSawIsTheLastCheck`, `contexts/payment/payment/internal/store/adjustment_cases_pg_test.go` `TestAChangedBalanceStopsEveryReason`

### Requirement: A person with the permission corrects and is audited first

`CreateAdjustment`, `ListAdjustments` and `ListReconciliationItems` SHALL be for staff with `wallet.adjust`, and nobody SHALL correct the own wallet. Missing or unfitting fields SHALL be `INVALID_ARGUMENT` before the audit. Batch ids and subjects SHALL be letters, digits and `._:/-`, at most 200. A missing expected balance SHALL be `INVALID_ARGUMENT`, and 0 SHALL be a balance. A target that does not exist, and for DEBT_REPAID and DEBT_WRITTEN_OFF a seller without an entry on the account SELLER in the ledger, SHALL be refused with `ADJUSTMENT_TARGET_UNKNOWN` before the audit. `payment.wallet_adjust` SHALL be written before the change, and without it nothing SHALL change. The log SHALL NOT hold the id of the seller or an amount. No error text of these calls and of `ListSellerDebts`, internal errors included, SHALL repeat an id or an amount.

#### Scenario: Wallet corrections: Who may correct

- **WHEN** a visitor, the seller, a member with `wallet.view` only, a service with the name of the permission, and a member with `wallet.adjust` create and list corrections and list the open items, and the last one corrects his own wallet
- **THEN** the visitor gets `UNAUTHENTICATED`, only the member with `wallet.adjust` is served, and his own wallet is `PERMISSION_DENIED`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/adjustment_test.go` `TestOnlyWalletAdjustOpensCorrections`, `contexts/payment/payment/internal/rpc/adjustment_test.go` `TestNobodyCorrectsTheOwnWallet`

#### Scenario: Wallet corrections: Unfitting fields are refused before the audit

- **WHEN** a correction has an amount of 0, no key, no expected balance, a wrong booking without a target, a repayment with a target or below 0, a write-off with a target, a batch or a subject with a space in it, 21 further items, one of `order_zero` or `payout_entry`, one that is named twice, one that is the target, or a repayment with further items
- **THEN** each is `INVALID_ARGUMENT`, and no audit entry is written
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/adjustment_test.go` `TestACorrectionNeedsItsFields`

#### Scenario: Wallet corrections: An unknown target is not audited

- **WHEN** a correction names a batch and an item that do not exist, and then a batch of another seller
- **THEN** all are refused with `ADJUSTMENT_TARGET_UNKNOWN`, and only the last one has an audit entry
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/adjustment_test.go` `TestAnUnknownTargetIsNotAudited`

#### Scenario: Wallet corrections: An unknown seller is not audited

- **WHEN** a repayment and a write-off name a seller without an entry on the account SELLER, and others a seller with entries and an erased one
- **THEN** the first two are refused with `ADJUSTMENT_TARGET_UNKNOWN`, no audit entry is written and nothing is booked, and the seller with entries and the erased one are found
- **VERIFIED BY**: `contexts/payment/payment/internal/store/adjustment_pg_test.go` `TestADebtReasonNeedsASellerWithEntries`, `contexts/payment/payment/internal/rpc/adjustment_test.go` `TestAnUnknownSellerIsNotAudited`

#### Scenario: Wallet corrections: An internal error repeats nothing

- **WHEN** the store fails with an error that holds the id of a batch, during `CreateAdjustment`, `ListAdjustments`, `ListReconciliationItems` and `ListSellerDebts`
- **THEN** each answer is INTERNAL with the text "internal error", and the log of `payment` has the cause without the batch and the seller
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/adjustment_test.go` `TestAnInternalErrorRepeatsNothing`

#### Scenario: Wallet corrections: The audit comes first

- **WHEN** a repayment is sent while the audit service is down, and again when it is up
- **THEN** the first is `UNAVAILABLE` and books nothing, the second has one audit entry with the seller as its target and the reason, the amount and the key, and the log holds neither the seller nor the amount
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/adjustment_test.go` `TestACorrectionIsAuditedFirst`

#### Scenario: Wallet corrections: Every refusal has its reason

- **WHEN** each of the nine refusals of a correction is caused
- **THEN** the answer has the code and the reason of the shared list, and its message has no id and no amount
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/adjustment_test.go` `TestEachRefusedCorrectionSaysWhy`

#### Scenario: Wallet corrections: Corrections are listed newest first

- **WHEN** 25 corrections of two sellers are listed page by page, all and of one seller, and with a broken cursor
- **THEN** each list has every correction once, newest first, with its target and without the persons, and the broken cursor is `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/payment/payment/internal/store/debts_pg_test.go` `TestTheCorrectionsNewestFirst`, `contexts/payment/payment/internal/rpc/adjustment_test.go` `TestTheListOfCorrectionsNamesNoPersonWhoDecided`

### Requirement: The comparison leaves out what a correction settled

A correction of a wrong booking SHALL store, with both texts, the item that it names, unless it is of `order_zero`, or the unresolved item that its batch explains, and each item of `also_settles`, and nothing else of the order. When the batch had no item yet, the next comparison SHALL store the item for this correction if the corrections of its lines left nothing of the fault, and SHALL otherwise report it with the rest. A further item SHALL be of the same order, unresolved, confirmed by two runs, not corrected before, without a missing booking and of `settlement_entry`, `cod_share` or `undo_batch`; one that is not SHALL refuse the whole call. An item that is named twice, or that is the target, SHALL be `INVALID_ARGUMENT`. The nightly comparison SHALL NOT report a difference whose rule, subject and both texts are stored, and SHALL report it again as soon as one text differs. It SHALL report an order under `order_zero` as long as its amount is wrong, whatever was corrected before. The answer SHALL name the items that will no longer be reported, without `order_zero`, which is judged by the amount.

#### Scenario: Wallet corrections: A corrected item closes

- **WHEN** the sale of an order is 1000 too high, two runs have seen it, staff correct it by -1000 through the item, and the comparison runs again
- **THEN** the answer names the item, no difference is found, the item is resolved, and the open items of the rule are 0
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/wallet_test.go` `TestACorrectedItemCloses`

#### Scenario: Wallet corrections: Only what staff name is settled

- **WHEN** two undos of one order have a batch that is 10000 too low for the seller, staff correct the first by +10000 through its line, and the comparison runs again
- **THEN** the answer names the item of the first undo only, and `undo_batch` still reports the second
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/wallet_test.go` `TestOnlyTheNamedItemsAreSettled`

#### Scenario: Wallet corrections: One fault under two rules

- **WHEN** a correction through the item of a sale names an item of `undo_batch` of the same order as a further one, and others name one of another order, one that a single run has seen, and one whose undo is not BOOKED
- **THEN** the first answers both items and neither is reported again, and each of the others is refused and writes nothing
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/wallet_test.go` `TestFurtherItemsAreSettledByName`

#### Scenario: Wallet corrections: A corrected payout moves on

- **WHEN** a payout of 200000 in PROCESSING has a batch of 180000, staff correct it by -20000 through the item, and the payout is then COMPLETED, and in another case FAILED with a way back of 180000
- **THEN** the first is not reported again, and the second is, with the amount +20000
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/wallet_test.go` `TestACorrectedPayoutMovesOn`

#### Scenario: Wallet corrections: Another fault of the same undo is reported

- **WHEN** an undo that was corrected gets a second wrong batch after the correction
- **THEN** `undo_batch` names the undo again with both faults
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/wallet_test.go` `TestAnotherFaultIsReportedAgain`

#### Scenario: Wallet corrections: Two faults of one undo have one text

- **WHEN** an undo has two wrong batches and the comparison runs 20 times
- **THEN** each run finds one difference for the undo with both faults and the same two texts
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/wallet_test.go` `TestASubjectHasOneDifference`

#### Scenario: Wallet corrections: A correction with a wrong amount is seen

- **WHEN** an order that was undone as a whole leaves its seller 1 dong by a wrong undo, and staff correct the undo by -1, and in another case by -2; an order that was undone at Agora's cost has no compensation of 475000, and staff correct the undo by +475000; an order that was undone as a whole leaves its seller 1000 after a mistaken correction of its right sale by +1000, staff correct it by -1000 through its item of `order_zero`, and then correct that correction by +1000; the commission of a sale was 1000 too high, staff corrected it by +1000, and the order is undone as a whole at the seller's cost, and in another case at Agora's cost
- **THEN** `order_zero` names the order with -2, the one whose correction was taken back, with the two texts of the first night, and the one at the seller's cost, which has 1000 too much, and none of the others
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/wallet_test.go` `TestACorrectedOrderEndsAtZero`

#### Scenario: Wallet corrections: A refused correction settles nothing

- **WHEN** a correction through an open item is refused because its event cannot be stored, and the comparison runs again
- **THEN** no text is stored as settled, and the item is still reported
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/wallet_test.go` `TestARefusedCorrectionSettlesNothing`

### Requirement: The open items are listed with the amount that the wallet lacks

`ListReconciliationItems` SHALL list the unresolved items of `settlement_entry`, `cod_share`, `undo_batch`, `order_zero` and `payout_entry` that two runs confirmed and no correction of their seller settled, oldest first, of all or of one seller or order, each with its seller, its order and a proposed amount. The nightly run SHALL store this amount: what the seller should have by the rule less what he has, earlier corrections of the item and of the lines that it explains included, and 0 when only accounts of Agora are wrong. For a payout that is REJECTED or FAILED the seller SHALL have its way back, unless it is unclaimed. An item whose booking is missing SHALL say so. An item SHALL say that the comparison has to run again when the order was corrected for this seller after the run, when the amount belongs to other texts, or when it has no amount. An item with an amount of other texts SHALL stay in the lists of its seller and its order; one without an amount SHALL have no seller and the amount 0. An item SHALL say when the account of its seller is erased, and one of `order_zero` when another item of the order comes first. A cursor of another list SHALL be `INVALID_ARGUMENT`. The call SHALL change nothing, and `CreateAdjustment` SHALL NOT compare an amount with the proposal.

#### Scenario: Wallet corrections: Each rule proposes its amount

- **WHEN** the run finds a sale of 476000 in place of 475000, a sale that was booked for another seller, a missing compensation of 475000, an undo with two batches that are 10000 and 500 too low, an order undone as a whole that leaves its seller 1, a payout of 200000 with a batch of 180000, and a sale whose xu and voucher accounts are exchanged
- **THEN** the amounts are -1000, +475000 for the right seller, +475000, +10500, -1, -20000 and 0
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/wallet_test.go` `TestEachRuleProposesItsAmount`

#### Scenario: Wallet corrections: A failed payout proposes its amount

- **WHEN** four payouts of 200000 FAILED: one without a way back, one that is unclaimed and has none either, one with a batch of 180000 and a right way back, and one with the same batch that was corrected by -20000 through its line before an item existed, and a right way back
- **THEN** the amounts of the first three are +200000, 0 and -20000, and the last one is not reported
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/wallet_test.go` `TestAFailedPayoutProposesItsAmount`

#### Scenario: Wallet corrections: A second fault proposes only itself

- **WHEN** an item of `undo_batch` was corrected by +10000 and this correction by -400, and a second batch of the undo then turns out 500 too low
- **THEN** the item is listed again after two runs with the amount +900
- **VERIFIED BY**: `contexts/payment/payment/internal/reconcile/wallet_test.go` `TestASecondFaultProposesOnlyItself`

#### Scenario: Wallet corrections: The list of the open items

- **WHEN** staff list 25 confirmed items of two sellers page by page, and of one seller and one order, beside an item that one run has seen, a resolved one, one of `ledger_batch` and one whose booking is missing, then correct one of two items of an order and list again
- **THEN** each confirmed item of the five rules stands there once, oldest first, with its seller and its order, the one without a booking says so, and after the correction the corrected one is gone and the other one of the order asks for a new comparison
- **VERIFIED BY**: `contexts/payment/payment/internal/store/reconciliation_items_pg_test.go` `TestTheOpenItemsOldestFirstAndFiltered`

#### Scenario: Wallet corrections: An item with an older amount keeps its seller

- **WHEN** the amount of a confirmed item belongs to other texts than the item, another confirmed item has no amount, and staff list all items, those of the seller, those of each order, and one page with the cursor of the list of corrections
- **THEN** the first stands in the list of all, of its seller and of its order with its seller, the second in the list of all and of its order without a seller and with the amount 0, both ask for a new comparison, and the foreign cursor is `INVALID_ARGUMENT`
- **VERIFIED BY**: `contexts/payment/payment/internal/store/reconciliation_items_pg_test.go` `TestWhatAnOpenItemSays`, `contexts/payment/payment/internal/rpc/adjustment_test.go` `TestACursorOfAnotherListIsRefused`

#### Scenario: Wallet corrections: The list says what the call would refuse

- **WHEN** a confirmed item lacks 1000 for an erased seller, another one has 1000 too much for him, and an order has open items of `undo_batch` and `order_zero`, in another case with the amount 0 at the undo
- **THEN** the first two say that the account is erased, `order_zero` says that another item comes first, and in the other case it does not
- **VERIFIED BY**: `contexts/payment/payment/internal/store/reconciliation_items_pg_test.go` `TestWhatAnOpenItemSays`

### Requirement: Open debts are listed by age and named in the wallet

`ListSellerDebts` SHALL be for staff with `wallet.view` and SHALL list the open debts, the oldest first, with the amount from the ledger, the peak, the cause, the order and the payouts that are still open. `GetWalletBalance` SHALL name cause, order and day of the debt while the balance is below 0, to the seller and to staff with `wallet.view`, and SHALL answer the amounts also when the row is missing. A debt that the ledger does not show SHALL be left out without ending its page or the list.

#### Scenario: Wallet corrections: Debts are listed oldest first

- **WHEN** 25 sellers fall into debt one after another, one of them has a payout of 100000 that waits for a decision, one raises his debt, one closes it, and the list is read page by page
- **THEN** it has the 24 open debts once each, oldest first, with amounts equal to the ledger, the higher peak, and 100000 of open payouts for the first
- **VERIFIED BY**: `contexts/payment/payment/internal/store/debts_pg_test.go` `TestTheOpenDebtsOldestFirst`, `contexts/payment/payment/internal/store/debts_pg_test.go` `TestAFaultyDebtDoesNotEndTheList`

#### Scenario: Wallet corrections: Who reads debts

- **WHEN** a seller, a member with `payout.view` only and one with `wallet.view` call `ListSellerDebts`
- **THEN** only the last one gets the list
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/debts_test.go` `TestDebtsNeedWalletView`

#### Scenario: Wallet corrections: The wallet names its debt

- **WHEN** a seller with a debt after a refund, one without a debt, and one below 0 whose row is missing read their balance
- **THEN** the first has the cause REFUND, the order and the day, the second has no debt, and the third has the amounts and no debt
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/wallet_balance_test.go` `TestTheWalletNamesItsDebt`

#### Scenario: Wallet corrections: The running service answers

- **WHEN** the service starts with its real wiring and staff correct a wallet and list debts
- **THEN** both calls are served
- **VERIFIED BY**: `contexts/payment/payment/internal/app/corrections_wiring_test.go` `TestTheRunningServiceCorrectsAWallet`

#### Scenario: Wallet corrections: The lists use their indexes

- **WHEN** the plans of the reads of debts, corrections, open items and settled texts are asked for with 100000 batches and 20000 corrections stored
- **THEN** each uses the index of the design, and apart from the count of all corrections none scans a whole table of corrections, settled items, batches or debts
- **VERIFIED BY**: `contexts/payment/payment/internal/store/debts_pg_test.go` `TestTheReadsOfCorrectionsUseTheirIndexes`

### Requirement: Every writer of a seller's entry looks at the debt

Each transaction of `payment` that writes an entry of a seller SHALL look at his debt once, after its last batch, unless it can take no more than the balance. A list SHALL name every writer with its call or the reason why it needs none.

#### Scenario: Wallet corrections: No writer is forgotten

- **WHEN** the test reads the Go sources of `payment`
- **THEN** each function that writes a batch is in the list, each transaction in it has exactly one call, and a writer that is missing fails the test
- **VERIFIED BY**: `contexts/payment/payment/internal/store/debt_writers_test.go` `TestEveryWriterOfASellerEntryLooksAtTheDebt`

#### Scenario: Wallet corrections: A refund after the payout opens a debt

- **WHEN** an order is credited, released and paid out, then refunded at the seller's cost, and in another case at Agora's cost, and a new sale follows
- **THEN** the first opens one debt with the cause REFUND and the order, which the sale closes, with one event each, and the second opens none
- **VERIFIED BY**: `contexts/payment/payment/internal/store/undo_debt_pg_test.go` `TestAnUndoBelowZeroOpensADebt`, `contexts/payment/payment/internal/store/undo_debt_pg_test.go` `TestARefundAfterThePayout`

### Requirement: Released money is announced once

`ReleaseOrder` SHALL write one event ORDER_RELEASED with the sum of the entries of the order that the seller of the release owns, when it stores the release and the sum is above 0. When the credit comes after the release, the transaction that writes the batch of the sale for this seller SHALL write it, and no other transaction. An order that leaves the seller nothing SHALL be silent.

#### Scenario: Wallet corrections: A release is told once

- **WHEN** an order with a net of 368515 is released three times, an order is released before its credit, a cancelled one and a cash order without xu and voucher are released, an order whose sale was booked for another seller is released, and the first order is corrected by +1000 after its event was purged from the outbox
- **THEN** the first two have one event each with their net, the others have none, and the correction writes CORRECTED only
- **VERIFIED BY**: `contexts/payment/payment/internal/store/released_order_pg_test.go` `TestAReleaseTellsOnceWithTheEntriesOfItsSeller`, `contexts/payment/payment/internal/store/released_order_pg_test.go` `TestAReleaseBeforeItsCreditAndTheSilentOnes`
