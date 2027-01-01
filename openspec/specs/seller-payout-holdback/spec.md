# seller-payout-holdback Specification

## Purpose
Defines how much of a seller's wallet may be withdrawn: sale proceeds stay in the platform until the refund window
has passed, so a refund of a fresh sale is always covered.

## Requirements

### Requirement: A refund consumes the held amount it was held for

A refund of a sale that is still held SHALL reduce that sale's held amount rather than the seller's
withdrawable money; a refund of a released sale SHALL reduce the withdrawable amount.

#### Scenario: A refund of a held sale leaves older proceeds withdrawable

- **WHEN** a seller has a released 300000 sale and a held 500000 sale, and the held sale is refunded in full
- **THEN** a payout of 300000 is accepted
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestHold_RefundOfHeldSaleLeavesOlderProceedsWithdrawable`

#### Scenario: A refund of a sale past the window reduces what can be paid out

- **WHEN** a seller's only credit is a released 500000 sale and 200000 of it is refunded
- **THEN** a payout of 300001 fails with `FAILED_PRECONDITION` `insufficient wallet balance` and a payout of
  300000 is accepted
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestHold_RefundPastWindowReducesWithdrawable`

### Requirement: A bank payout request is one store transaction

`RequestPayout` SHALL take the per-seller lock, check the balance and the hold, insert the `payout_requests` row and write the batch `payout:<payout_id>`, which takes the amount from the wallet, in one database transaction. A failure at any step SHALL roll the whole transaction back: no batch and no payout request remain.

#### Scenario: A failed payout row insert leaves no debit and no compensating row
- **WHEN** the payout-request insert step of `RequestPayout` or the write of the batch fails
- **THEN** the call returns an error, the seller's ledger has 0 `PAYOUT` entries (no debit, no return) and `payout_requests` has 0 rows for the seller
- **VERIFIED BY**: `payment` `internal/store` `TestRequestPayoutTxRollsBackDebitWhenInsertFails` (Postgres integration)

#### Scenario: A successful request writes the debit and the row together
- **WHEN** a VERIFIED seller with 500000 withdrawable requests a bank payout of 200000
- **THEN** the ledger has exactly one PENDING `PAYOUT` entry of -200000, `payout_requests` has one PENDING row of 200000 whose id is the reference of the entry, and the balance is 300000
- **VERIFIED BY**: `payment` `internal/payment` `TestService_RequestPayout`

#### Scenario: A refused payout writes nothing
- **WHEN** the amount is above the balance, or above the withdrawable amount
- **THEN** the call fails with `FAILED_PRECONDITION` (`insufficient wallet balance` or the hold message), and the ledger and `payout_requests` are unchanged
- **VERIFIED BY**: `payment` `internal/payment` `TestRequestPayoutRefusalWritesNothing`

#### Scenario: Concurrent payout requests cannot overdraw
- **WHEN** a seller with 100000 withdrawable sends eight concurrent `RequestPayout` calls of 40000, each with its own idempotency key
- **THEN** exactly two succeed, six fail with `FAILED_PRECONDITION`, and the ledger and `payout_requests` each hold exactly two payout rows
- **VERIFIED BY**: `payment` `internal/store` `TestRequestPayoutTxConcurrentRequestsCannotOverdraw` (Postgres integration)

### Requirement: A bank payout request is idempotent on its key

`RequestPayoutRequest.idempotency_key` SHALL be required (1 to 64 characters of `[A-Za-z0-9._:-]`); an empty or invalid key SHALL fail with `INVALID_ARGUMENT` before the verification gate, the ledger or the payout table is touched. The debit SHALL be keyed on the seller and the key inside the payout transaction, and `payout_requests` SHALL hold the key with a unique constraint per seller. A repeat of the same key and amount by the same seller SHALL return the first payout and debit nothing, even if the balance has since dropped or the repeat carries other bank details; the same key with another amount SHALL fail with `ALREADY_EXISTS` and write nothing. The same key from another seller SHALL create that seller's own payout.

#### Scenario: A repeated key debits once and returns the first payout
- **WHEN** a seller sends `RequestPayout` of 200000 with key "k-1" twice
- **THEN** both calls return the same payout id, the ledger has exactly one `PAYOUT` entry of -200000 and the balance is reduced once
- **VERIFIED BY**: `payment` `internal/payment` `TestRequestPayoutRepeatedKeyDebitsOnce`

#### Scenario: Eight concurrent calls with one key debit once
- **WHEN** a seller sends eight concurrent `RequestPayout` calls with the same key
- **THEN** every call returns the same payout id and exactly one `PAYOUT` entry and one `payout_requests` row exist
- **VERIFIED BY**: `payment` `internal/store` `TestRequestPayoutTxConcurrentSameKeyDebitsOnce` (Postgres integration)

#### Scenario: A replay after the balance dropped still returns the first payout
- **WHEN** the seller repeats key "k-1" after the balance fell below the amount
- **THEN** the call returns the first payout with no refusal and writes nothing
- **VERIFIED BY**: `payment` `internal/payment` `TestRequestPayoutReplayAfterBalanceDropReturnsFirst`

#### Scenario: A repeated key with another amount is refused
- **WHEN** a seller sends `RequestPayout` of 200000 with key "k-1", then 300000 with key "k-1"
- **THEN** the second call fails with `ALREADY_EXISTS`, exactly one payout and one `PAYOUT` entry of -200000 exist
- **VERIFIED BY**: `payment` `internal/payment` `TestRequestPayoutSameKeyOtherAmountIsRefused`

#### Scenario: Different keys make different payouts
- **WHEN** a seller sends two `RequestPayout` calls of 100000 with keys "k-1" and "k-2"
- **THEN** two payouts and two debits exist
- **VERIFIED BY**: `payment` `internal/payment` `TestRequestPayoutDifferentKeysDebitTwice`

#### Scenario: A missing or malformed key is rejected before anything is read
- **WHEN** a seller calls `RequestPayout` with an empty key, or a key of 65 characters, or a key containing a space
- **THEN** each call fails with `INVALID_ARGUMENT`, `GetVerificationStatus` is not called and the ledger and `payout_requests` are unchanged
- **VERIFIED BY**: `payment` `internal/rpc` `TestRequestPayoutRejectsMissingOrMalformedKey`

#### Scenario: Another seller reusing a key gets its own payout and cannot read the first
- **WHEN** seller B calls `RequestPayout` with the key seller A already used
- **THEN** B receives a new payout owned by B, A's payout is unchanged, and a user who is not the `seller_id` still gets `PERMISSION_DENIED`
- **VERIFIED BY**: `payment` `internal/payment` `TestRequestPayoutKeyIsScopedPerSeller`

### Requirement: An administrator or service resolves a pending payout

`PaymentService.ResolvePayout(payout_id, outcome, reason)` SHALL accept only a principal of type user holding `payout.decide` or a SERVICE principal holding scope `payment:write`; a seller or buyer principal SHALL get `PERMISSION_DENIED` and no principal `UNAUTHENTICATED`. `outcome` SHALL be COMPLETED or REJECTED (any other value is `INVALID_ARGUMENT`); `reason` is at most 200 characters and SHALL NOT be blank for REJECTED (`INVALID_ARGUMENT` before the audit write), because the seller reads it. Only a PENDING payout SHALL be resolvable (PROCESSING, and a payout resolved with the other outcome, is `FAILED_PRECONDITION`); an unknown payout SHALL be `NOT_FOUND`. Resolving in one transaction under the seller lock SHALL set the payout row status, record the reason and the resolve time, and for REJECTED write the batch `payout:<payout_id>:back` of the full amount, so the balance is restored. A second resolve with the same outcome SHALL be a no-op success returning the resolved payout with `already_resolved` true and writing nothing to the payout or the ledger; the first resolver and reason are kept. The resolve that moves the payout SHALL answer `already_resolved` false. The REJECTED path SHALL refuse with `FAILED_PRECONDITION`, writing nothing, when the batch `payout:<payout_id>` of the request does not exist. The resolve SHALL run through the audit gate as the staff refund does, recording an audit event with the outcome, and the payout row SHALL store the resolver's fingerprint (never the raw principal id). A refusal because the payout is not PENDING SHALL carry `ErrorInfo` reason `PAYOUT_NOT_PENDING`. The answer SHALL mask the account number of the resolved payout. `ListPayoutHistory` SHALL return `resolution_reason` and `resolved_at` of a resolved payout. The gateway routes the RPC for `payout.decide` (see `edge-route-policy`).

#### Scenario: Completing a payout moves the row and the ledger entry out of PENDING
- **WHEN** a member with `payout.decide` resolves a PENDING payout of 200000 with outcome COMPLETED
- **THEN** the payout reads COMPLETED, its `PAYOUT` line reads COMPLETED, the balance is unchanged and `GetPayoutObligations.pending_payouts` for the seller drops by 1
- **VERIFIED BY**: `payment` `internal/store` `TestResolvePayoutCompletedMovesRowAndLedgerEntry`

#### Scenario: Rejecting a payout returns the amount in the same transaction
- **WHEN** a service principal resolves a PENDING payout of 200000 with outcome REJECTED and a reason
- **THEN** the payout reads REJECTED, its `PAYOUT` line reads REJECTED, exactly one line of +200000 with status REJECTED and the payout as its reference exists, and the balance is back to its value before the request
- **VERIFIED BY**: `payment` `internal/store` `TestResolvePayoutRejectedReturnsAmountAtomically`

#### Scenario: A failure while returning the amount leaves the payout PENDING
- **WHEN** the reversal insert of a REJECTED resolve fails
- **THEN** the call returns an error and the payout row and its ledger entry still read PENDING
- **VERIFIED BY**: `payment` `internal/store` `TestResolvePayoutRolledBackWhenReversalFails`

#### Scenario: Resolving twice with the same outcome is a no-op
- **WHEN** the same payout is resolved REJECTED twice
- **THEN** the second call succeeds, exactly one reversal entry exists and the balance was restored once
- **VERIFIED BY**: `payment` `internal/store` `TestResolvePayoutSameOutcomeTwiceIsNoop`

#### Scenario: Payout queue: A repeated resolve says that the payout was already resolved
- **WHEN** one member with `payout.decide` resolves a PENDING payout and a second member resolves it with the same outcome, once for COMPLETED and once for REJECTED
- **THEN** the first answer has `already_resolved` false and the second has it true
- **VERIFIED BY**: `payment` `internal/rpc` `TestResolvePayoutRepeatSaysAlreadyResolved`, `payment` `internal/store` `TestResolvePayoutSameOutcomeTwiceIsNoop`

#### Scenario: Resolving with the other outcome is refused
- **WHEN** a payout already COMPLETED is resolved REJECTED, and a payout already REJECTED is resolved COMPLETED
- **THEN** each call fails with `FAILED_PRECONDITION` reason `PAYOUT_NOT_PENDING` and nothing changes
- **VERIFIED BY**: `payment` `internal/store` `TestResolvePayoutOtherOutcomeIsRefused`, `payment` `internal/rpc` `TestResolvePayoutOtherOutcomeCarriesItsReason`

#### Scenario: Concurrent opposite resolves leave exactly one outcome
- **WHEN** a COMPLETED and a REJECTED resolve of one payout run concurrently, repeated 50 times
- **THEN** in every run exactly one succeeds, the other fails with `FAILED_PRECONDITION`, and the ledger is consistent with the winner (never both a COMPLETED entry and a reversal)
- **VERIFIED BY**: `payment` `internal/store` `TestResolvePayoutConcurrentOppositeOutcomes` (Postgres integration)

#### Scenario: An unknown payout is not found and an invalid outcome is rejected
- **WHEN** ResolvePayout is called for an unknown payout id, and in another call with outcome unspecified
- **THEN** the calls fail with `NOT_FOUND` and `INVALID_ARGUMENT`
- **VERIFIED BY**: `payment` `internal/rpc` `TestResolvePayoutUnknownAndInvalid`

#### Scenario: A seller cannot resolve their own payout
- **WHEN** the seller who owns a PENDING payout calls ResolvePayout with outcome REJECTED, and in another call a SERVICE principal without `payment:write` calls it
- **THEN** both calls fail with `PERMISSION_DENIED` and the payout still reads PENDING
- **VERIFIED BY**: `payment` `internal/rpc` `TestResolvePayoutRefusesSellerAndUnscopedService`

#### Scenario: An anonymous caller is refused
- **WHEN** a call without a principal reaches ResolvePayout
- **THEN** the call fails with `UNAUTHENTICATED`
- **VERIFIED BY**: `payment` `internal/rpc` `TestResolvePayoutAnonymousRefused`

#### Scenario: A payout in PROCESSING is not resolvable
- **WHEN** a member with `payout.decide` resolves a payout whose status is PROCESSING
- **THEN** the call fails with `FAILED_PRECONDITION` and nothing changes
- **VERIFIED BY**: `payment` `internal/store` `TestResolvePayoutProcessingIsRefused`

#### Scenario: Rejecting a payout without a pending ledger entry is refused
- **WHEN** a PENDING payout whose batch `payout:<payout_id>` does not exist is resolved REJECTED
- **THEN** the call fails with `FAILED_PRECONDITION`, no reversal entry exists and the payout still reads PENDING
- **VERIFIED BY**: `payment` `internal/store` `TestResolvePayoutRejectedWithoutPendingEntryIsRefused`

#### Scenario: A resolve is audited and records its resolver
- **WHEN** a member with `payout.decide` resolves a PENDING payout with outcome COMPLETED
- **THEN** one audit event for the resolve is recorded through the audit gate and the payout row carries the member's fingerprint
- **VERIFIED BY**: `payment` `internal/rpc` `TestResolvePayoutIsAuditedWithResolver`

#### Scenario: Payout queue: A rejection without a reason is refused
- **WHEN** a member with `payout.decide` resolves a PENDING payout REJECTED with an empty reason, and in another call with a reason of spaces only
- **THEN** both calls fail with `INVALID_ARGUMENT`, no audit event is written and the payout still reads PENDING
- **VERIFIED BY**: `payment` `internal/rpc` `TestResolvePayoutRejectedNeedsAReason`

#### Scenario: Payout queue: The seller reads the outcome in the payout history
- **WHEN** a member with `payout.decide` rejects a payout with the reason "Sai số tài khoản" and the seller calls `ListPayoutHistory`
- **THEN** the payout reads REJECTED with that reason and a resolve time, and a PENDING payout has neither
- **VERIFIED BY**: `payment` `internal/rpc` `TestListPayoutHistoryShowsTheResolution`

### Requirement: A payout is completed only while the seller's money covers it

`ResolvePayout` with outcome COMPLETED SHALL be refused with `FAILED_PRECONDITION` and `ErrorInfo` reason `SELLER_BALANCE_SHORT` when the seller's ledger balance minus the money on hold is below 0. The held money is the `held` sum of the payout request rule at the time of the resolve. The check SHALL run under the seller lock in the transaction of the resolve, after the check for a repeat of the same outcome, and a refusal SHALL write nothing to the ledger or the payout row. REJECTED SHALL NOT be subject to this rule.

#### Scenario: Payout queue: A payout whose money was refunded can only be rejected
- **WHEN** a seller with a released credit of 100 requests a payout of 100, the sale is refunded in full, and a member with `payout.decide` resolves the payout COMPLETED and then REJECTED
- **THEN** COMPLETED fails with `FAILED_PRECONDITION` reason `SELLER_BALANCE_SHORT` and the payout still reads PENDING, and REJECTED succeeds and the balance is 0
- **VERIFIED BY**: `payment` `internal/payment` `TestResolvePayoutRefusesCompletedAfterTheMoneyWasRefunded` (Postgres integration), `payment` `internal/rpc` `TestResolvePayoutShortBalanceCarriesItsReason`

#### Scenario: Payout queue: A new sale still on hold does not hide the debt
- **WHEN** the same seller also has a new sale of 200 inside the hold window and a member with `payout.decide` resolves the payout COMPLETED
- **THEN** the call fails with `FAILED_PRECONDITION` reason `SELLER_BALANCE_SHORT`
- **VERIFIED BY**: `payment` `internal/payment` `TestResolvePayoutHeldSaleDoesNotCoverTheDebt` (Postgres integration)

#### Scenario: Payout queue: Rejecting one payout makes the other one payable
- **WHEN** a seller with a released credit of 100 requests two payouts of 50, 50 of the sale is refunded, and a member with `payout.decide` rejects one payout
- **THEN** COMPLETED of the other payout was refused before the rejection and succeeds after it
- **VERIFIED BY**: `payment` `internal/payment` `TestResolvePayoutRejectingOneMakesTheOtherCompletable` (Postgres integration)

#### Scenario: Payout queue: Repeating a completed payout is never refused
- **WHEN** a payout is COMPLETED, the sale is refunded in full afterwards, and the payout is resolved COMPLETED again
- **THEN** the call returns the resolved payout and the ledger does not change
- **VERIFIED BY**: `payment` `internal/payment` `TestResolvePayoutRepeatOfCompletedIsNotChecked` (Postgres integration)

### Requirement: An administrator lists the payouts of one status

`PaymentService.ListPayouts(status, page)` SHALL accept only a principal of type user holding `payout.view`; any other principal SHALL get `PERMISSION_DENIED` and no principal `UNAUTHENTICATED`. `status` SHALL name a payout status, otherwise `INVALID_ARGUMENT`. Rows SHALL be ordered by request time and id, oldest first, 20 per page by default and at most 100. The cursor SHALL name the last row seen, so a payout resolved between two pages neither hides nor repeats another payout; a malformed cursor is `INVALID_ARGUMENT`. Each row SHALL carry the payout, the seller's ledger balance and `can_complete`, which is true exactly when the payout is PENDING and COMPLETED would pass the balance rule. The balances of a page SHALL come from one query for all its sellers. The full account number SHALL be returned only for a PENDING payout; for every other status the server SHALL return a mask that shows at most the last 4 characters.

#### Scenario: Payout queue: Pages stay stable while payouts are resolved
- **WHEN** 5 payouts are PENDING, two of them requested at the same instant, a member with `payout.view` reads a page of 2, the first payout is resolved, and the admin reads the next pages
- **THEN** the pages list the 5 payouts once each, oldest first
- **VERIFIED BY**: `payment` `internal/store` `TestListPayoutsByStatusPagesOldestFirst` (Postgres integration)

#### Scenario: Payout queue: Each row says whether the payout can be completed
- **WHEN** seller A has a covered PENDING payout, and seller B has one whose money was refunded and a new sale on hold
- **THEN** both rows carry their seller's ledger balance, `can_complete` is true for A and false for B
- **VERIFIED BY**: `payment` `internal/store` `TestSellerFundsMatchesTheResolveRule` (Postgres integration), `payment` `internal/rpc` `TestListPayoutsReturnsBalanceAndCanComplete`

#### Scenario: Payout queue: Only an admin may list payouts
- **WHEN** a seller, a service principal with `payment:write` and a caller without a principal call `ListPayouts`
- **THEN** the first two get `PERMISSION_DENIED` and the last gets `UNAUTHENTICATED`
- **VERIFIED BY**: `payment` `internal/rpc` `TestListPayoutsNeedsAdmin`

#### Scenario: Payout queue: The account number is masked once a payout is resolved
- **WHEN** a member with `payout.view` and `payout.decide` lists PENDING payouts, completes one with the account number "0123456789" and lists COMPLETED payouts
- **THEN** the PENDING row carries the full number, and the resolve answer and the COMPLETED row carry "******6789"
- **VERIFIED BY**: `payment` `internal/rpc` `TestListPayoutsMasksResolvedAccountNumbers`

#### Scenario: Payout queue: An invalid list request is rejected
- **WHEN** a member with `payout.view` calls `ListPayouts` without a status, with an unknown status, and with a malformed cursor
- **THEN** each call fails with `INVALID_ARGUMENT`
- **VERIFIED BY**: `payment` `internal/rpc` `TestListPayoutsRejectsAnInvalidRequest`

### Requirement: Money of a banned seller stays until a person decides

`payment` SHALL store status and time of each `UserStatusChanged`, in the consumer group `payment.account-status` that starts at the beginning of `identity.events`, and an older event SHALL change nothing. The same group SHALL delete the row on `UserErased`. For a seller with status `banned`, `RequestPayout` SHALL fail with `FAILED_PRECONDITION`, reason `SELLER_BANNED`, except for a repeated idempotency key, which returns the first payout. `ResolvePayout` with COMPLETED SHALL fail the same way unless `release_banned` is set; REJECTED SHALL work as before. `release_banned` SHALL be accepted only from a principal of type user with `payout.decide` (`PERMISSION_DENIED`) and only with COMPLETED (`INVALID_ARGUMENT`), and the audit entry SHALL hold it. Status and decision SHALL take the seller lock. `ListPayouts` SHALL carry `seller_banned`; `can_complete` SHALL speak of the money only.

#### Scenario: Banned money: A request before the ban
- **WHEN** a seller asks for a payout, is banned, and a member with `payout.decide` completes it without and then with the release
- **THEN** the first call is refused with `SELLER_BANNED`, the second pays and its audit entry holds `release_banned`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/banned_seller_test.go` `TestThePayoutOfABannedSellerNeedsARelease`

#### Scenario: Banned money: Rejecting works
- **WHEN** a member with `payout.decide` rejects the payout of a banned seller
- **THEN** the amount is back in the balance
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/banned_seller_test.go` `TestThePayoutOfABannedSellerCanBeRejected`

#### Scenario: Banned money: A new request
- **WHEN** a banned seller asks for a payout, and repeats a key from before the ban
- **THEN** the first is refused with `SELLER_BANNED`, the second returns the first payout
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/banned_seller_test.go` `TestABannedSellerCannotAskForAPayout`

#### Scenario: Banned money: A service cannot release
- **WHEN** a service with `payment:write` completes with the release, and a member with `payout.decide` rejects with it
- **THEN** the first gets `PERMISSION_DENIED`, the second `INVALID_ARGUMENT`, and nothing is audited
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/banned_seller_test.go` `TestOnlyAPersonReleasesMoneyOfABannedSeller`

#### Scenario: Banned money: Old and late events
- **WHEN** a ban was sent before the first start of the group, an older `active` arrives later, and then the ban is lifted
- **THEN** the seller is banned until the last event
- **VERIFIED BY**: `contexts/payment/payment/internal/events/account_status_kafka_test.go` `TestABanBeforeTheFirstStartIsApplied`; `contexts/payment/payment/internal/store/account_status_pg_test.go` `TestAnOlderStatusChangesNothing`

#### Scenario: Banned money: A ban at the moment of the decision
- **WHEN** 20 decisions and bans run at the same time
- **THEN** no payout is completed after the ban is stored
- **VERIFIED BY**: `contexts/payment/payment/internal/store/account_status_pg_test.go` `TestABanAndADecisionDoNotOverlap`

#### Scenario: Banned money: Erasure
- **WHEN** the account of a banned seller is erased
- **THEN** no status row is left
- **VERIFIED BY**: `contexts/payment/payment/internal/events/account_status_test.go` `TestTheErasureDeletesTheStatus`

### Requirement: Proceeds are held until the order can no longer be returned

The withdrawable amount SHALL be `max(0, balance - held)`. `balance` SHALL be the ledger sum. `held` SHALL be, for each order without a stored `OrderReturnsClosed`, the sum of all entries of the seller for that order, never below 0 for one order, and then the sum over the orders, plus the open cash debts of the seller (`cash-debts`). It SHALL NOT depend on the kind of an entry, so a compensation is held like a sale, and the debt of one order SHALL NOT free the held money of another. Payouts and plan fees belong to no order and SHALL NOT count. `RequestPayout` SHALL refuse an amount above the withdrawable amount and write nothing, decided in the transaction and under the seller lock that write the payout. No setting SHALL shorten or switch off the hold. The release of an order SHALL NOT end a cash debt. The release SHALL be stored by order id, also when no credit of the order exists yet, and a repeated event SHALL change nothing.

#### Scenario: Payout hold: An order on its way or in its window adds nothing
- **WHEN** a seller has one paid order, one shipped order and one completed order without `OrderReturnsClosed`, and asks for a payout of 1
- **THEN** it fails with `FAILED_PRECONDITION`, the ledger has no `PAYOUT` entry and the balance is the full sum
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestProceedsAreHeldUntilTheReturnsAreClosed`

#### Scenario: Payout hold: A closed order is payable
- **WHEN** `OrderReturnsClosed` arrives for one of two orders of 300000 and 500000
- **THEN** a payout of the first amount is accepted, and one more of 1 is refused as held
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestOnlyTheClosedOrderIsPayable`

#### Scenario: Payout hold: The release comes before the credit
- **WHEN** `OrderReturnsClosed` of a cash order is handled before its `OrderCompleted`
- **THEN** the share of the platform is withdrawable as soon as it is credited
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/returns_closed_test.go` `TestAReleaseBeforeTheCreditCounts`

#### Scenario: Payout hold: The event comes twice
- **WHEN** the same event is handled twice
- **THEN** one release is stored and the second succeeds
- **VERIFIED BY**: `contexts/payment/payment/internal/settlement/returns_closed_test.go` `TestARepeatedReleaseChangesNothing`

#### Scenario: Payout hold: A held sale is held net
- **WHEN** a held sale has a commission and two partial refunds
- **THEN** exactly the rest is held, and older released money stays withdrawable
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestAHeldSaleIsHeldNetOfItsDeductions`

#### Scenario: Payout hold: Payouts at the same time
- **WHEN** 8 payouts of 40000 run at the same time with 100000 withdrawable and 500000 held
- **THEN** exactly 2 succeed
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestHold_ConcurrentPayoutsCannotOverdraw`

#### Scenario: Payout hold: From the sale to the payout
- **WHEN** a buyer pays an order of a new seller, the seller asks for a payout, the order is shipped, completed and its window ends
- **THEN** the first request is refused as held, and a request after the window is accepted
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/payout_hold.feature` `Payout hold: From the sale to the payout`

#### Scenario: Payout hold: Any kind of entry of an open order is held

- **WHEN** a batch of every kind that belongs to an order is written for an order that is not released, and then `OrderReturnsClosed` of it arrives
- **THEN** the whole sum of the order is held before the event and withdrawable after it
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestAnyKindOfEntryOfAnOpenOrderIsHeld`

#### Scenario: Payout hold: The debt of one order frees nothing

- **WHEN** a seller has a held sale of 500000 and another order that stands at -5000
- **THEN** 500000 are held, the balance is 495000 and nothing can be withdrawn
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestTheDebtOfOneOrderFreesNothing`

#### Scenario: Payout hold: A release does not end a cash debt

- **WHEN** a seller has one order of 500000 and an open cash debt of 75290, and `OrderReturnsClosed` of the order arrives
- **THEN** 424710 can be withdrawn and 75290 stays held
- **VERIFIED BY**: `contexts/payment/payment/internal/store/cash_debt_pg_test.go` `TestAReleaseDoesNotEndACashDebt`

### Requirement: A payout refusal says why without amounts

An amount above the balance SHALL fail with `FAILED_PRECONDITION` and the message `insufficient wallet balance`. An amount within the balance and above the withdrawable amount SHALL fail with `FAILED_PRECONDITION`, reason `FUNDS_ON_HOLD` and the message `amount is held while its orders can be returned`. No message SHALL hold an amount or a date.

#### Scenario: Payout refusal: Too much and held
- **WHEN** a seller with 500000, all held, asks for 500001 and for 100000
- **THEN** the first is refused as insufficient, the second as held, and neither message holds a number
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/ledger_integrity_test.go` `TestPayoutRefusalsHeldVsInsufficient`

### Requirement: A fee after a payout request does not block the payout

A PENDING payout SHALL be completed only while `balance + fees >= held`, where `fees` are the plan fees booked after the payout was requested, as a positive amount. `can_complete` of the payout queue SHALL follow the same rule.

#### Scenario: Payout cover: A plan fee took held money
- **WHEN** a seller with 100000 free and 400000 held asks for 100000, and a plan fee of 199000 is charged
- **THEN** the payout can be completed and `can_complete` is true
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_cover_test.go` `TestAFeeAfterTheRequestDoesNotBlockThePayout`

#### Scenario: Payout cover: A refund still blocks
- **WHEN** the released sale behind a requested payout is refunded in full
- **THEN** completing is refused with `SELLER_BALANCE_SHORT` and `can_complete` is false
- **VERIFIED BY**: `contexts/payment/payment/internal/store/payout_cover_test.go` `TestARefundAfterTheRequestBlocksThePayout`

### Requirement: The wallet shows what can be paid out

`GetWalletBalance` SHALL return the balance, the withdrawable amount and the held amount, the last never above the balance and never below 0. The wallet page of the seller app SHALL show the withdrawable amount as "Có thể rút" and the held one as "Đang giữ" with the reason, and the payout form SHALL check against the withdrawable amount. While the balance is negative the page SHALL also show the debt as "Đang nợ".

#### Scenario: Wallet: Free and held money
- **WHEN** a seller has 300000 released and 500000 held
- **THEN** the call returns 800000, 300000 and 500000, and the page shows the last two under their names
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/wallet_balance_test.go` `TestTheWalletSplitsFreeAndHeldMoney`; `apps/seller/src/app/seller/wallet/page.test.tsx` `shows what can be paid out and what is held`

#### Scenario: Wallet: Held money that a fee has used
- **WHEN** a seller has 500000 held and paid a fee of 199000
- **THEN** held is 301000 and withdrawable is 0
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/wallet_balance_test.go` `TestHeldMoneyIsAtMostTheBalance`

#### Scenario: Wallet: A debt is shown
- **WHEN** a seller's balance is -199000
- **THEN** the page shows 199000 under "Đang nợ"
- **VERIFIED BY**: `apps/seller/src/app/seller/wallet/page.test.tsx` `shows the debt of a negative balance`

#### Scenario: Wallet: More than is free
- **WHEN** a seller types an amount above the withdrawable one and below the balance
- **THEN** the form refuses it without a call
- **VERIFIED BY**: `apps/seller/src/features/seller/PayoutButton.test.tsx` `refuses an amount above what can be paid out`
