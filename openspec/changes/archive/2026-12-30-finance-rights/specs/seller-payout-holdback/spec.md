## MODIFIED Requirements

### Requirement: An administrator or service resolves a pending payout

`PaymentService.ResolvePayout(payout_id, outcome, reason)` SHALL accept only a principal of type user holding `payout.decide` or a SERVICE principal holding scope `payment:write`; a seller or buyer principal SHALL get `PERMISSION_DENIED` and no principal `UNAUTHENTICATED`. `outcome` SHALL be COMPLETED or REJECTED (any other value is `INVALID_ARGUMENT`); `reason` is at most 200 characters and SHALL NOT be blank for REJECTED (`INVALID_ARGUMENT` before the audit write), because the seller reads it. Only a PENDING payout SHALL be resolvable (PROCESSING, and a payout resolved with the other outcome, is `FAILED_PRECONDITION`); an unknown payout SHALL be `NOT_FOUND`. Resolving in one transaction under the seller lock SHALL set the payout row status, record the reason and the resolve time, and move the payout's `PAYOUT` ledger entry out of PENDING: COMPLETED sets the entry COMPLETED; REJECTED sets the entry REJECTED and appends one positive `PAYOUT` entry with status REJECTED and reference `payout-reject:<payout_id>` of the full amount, so the balance is restored. A second resolve with the same outcome SHALL be a no-op success returning the resolved payout with `already_resolved` true and writing nothing to the payout or the ledger; the first resolver and reason are kept. The resolve that moves the payout SHALL answer `already_resolved` false. The REJECTED path SHALL move exactly one PENDING `PAYOUT` entry linked to the payout and SHALL refuse with `FAILED_PRECONDITION`, writing nothing, when no such entry exists. The resolve SHALL run through the audit gate as the staff refund does, recording an audit event with the outcome, and the payout row SHALL store the resolver's fingerprint (never the raw principal id). A refusal because the payout is not PENDING SHALL carry `ErrorInfo` reason `PAYOUT_NOT_PENDING`. The answer SHALL mask the account number of the resolved payout. `ListPayoutHistory` SHALL return `resolution_reason` and `resolved_at` of a resolved payout. The gateway routes the RPC for `payout.decide` (see `edge-route-policy`).

#### Scenario: Completing a payout moves the row and the ledger entry out of PENDING
- **WHEN** a member with `payout.decide` resolves a PENDING payout of 200000 with outcome COMPLETED
- **THEN** the payout reads COMPLETED, its `PAYOUT` ledger entry reads COMPLETED, the balance is unchanged and `GetPayoutObligations.pending_payouts` for the seller drops by 1
- **VERIFIED BY**: `payment` `internal/store` `TestResolvePayoutCompletedMovesRowAndLedgerEntry`

#### Scenario: Rejecting a payout returns the amount in the same transaction
- **WHEN** a service principal resolves a PENDING payout of 200000 with outcome REJECTED and a reason
- **THEN** the payout reads REJECTED, the original `PAYOUT` entry reads REJECTED, exactly one `PAYOUT` entry of +200000 with status REJECTED and reference `payout-reject:<payout_id>` exists, and the balance is back to its value before the request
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
- **WHEN** a PENDING payout whose `ledger_entry_id` is empty or points at no PENDING `PAYOUT` entry is resolved REJECTED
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
