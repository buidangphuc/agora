# seller-payout-holdback Specification

## Purpose
Defines how much of a seller's wallet may be withdrawn: sale proceeds stay in the platform until the refund window
has passed, so a refund of a fresh sale is always covered.

## Requirements

### Requirement: Payouts draw only on proceeds outside the hold window

The withdrawable amount SHALL be `max(0, balance − held)`, where:

- `balance` is the ledger sum.
- `held` is a sum over the seller's `COMPLETED` `ORDER_SETTLEMENT` credits created within the hold window. Each credit
  contributes the credit plus the `REFUND_DEDUCTION` entries of every refund of the credited payment, plus the
  `COMMISSION` entry of the credited payment, plus the `COMMISSION_REVERSAL` entries of every refund of the credited
  payment, plus the `PLATFORM_VOUCHER_CLAWBACK` entries of every refund of the credited payment, never below 0. A deduction, a reversal or a clawback belongs to the payment through its refund, because it references
  the refund, not the payment; a commission references the payment.

`RequestPayout` SHALL refuse any amount above the withdrawable amount and write nothing (no
ledger entry, no payout request). The decision SHALL be made in the same per-seller serialised store transaction that writes the
payout debit and the payout request. `GetWalletBalance` and `GetSellerWallet` SHALL keep returning the full ledger sum, held proceeds
included.

#### Scenario: Fresh sale proceeds cannot be paid out

- **WHEN** a seller's only entry is a 500000 credit written moments ago and the seller requests a payout of
  100000
- **THEN** the call fails with `FAILED_PRECONDITION` and the ledger has no `PAYOUT` entry
- **AND** both `GetWalletBalance` and `GetSellerWallet` still return 500000
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/ledger_integrity_test.go` `TestPayoutRefusalsHeldVsInsufficient`; `contexts/payment/payment/internal/store/holdback_test.go` `TestHold_FreshProceedsCannotBePaidOut`

#### Scenario: Proceeds can be paid out once the hold window passes

- **WHEN** the same seller waits until the credit is older than the hold window and requests a payout of
  500000
- **THEN** the payout is accepted with a `PENDING` `PAYOUT` entry of -500000
- **AND** the balance becomes 0
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestHold_ProceedsPastWindowCanBePaidOut`

#### Scenario: Only the proceeds inside the window are held

- **WHEN** a seller has a 300000 credit older than the hold window and a 500000 credit written moments ago, and
  requests a payout of 300000 and then one of 1
- **THEN** the first payout is accepted
- **AND** the second fails with `FAILED_PRECONDITION` as held
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestHold_OnlyInWindowProceedsAreHeld`

#### Scenario: A held sale is held net of its commission

- **WHEN** a seller has a 300000 credit older than the hold window, and a 310000 credit written moments ago with a
  14000 `COMMISSION` entry, and requests a payout of 300000 and then one of 1
- **THEN** the first payout is accepted
- **AND** the second fails with `FAILED_PRECONDITION` as held, because 296000 is held and the balance is 296000
- **VERIFIED BY**: `contexts/payment/payment/internal/store/commission_holdback_test.go` `TestHeldNet_HeldSaleIsHeldNetOfItsCommission`, `contexts/payment/payment/internal/store/commission_holdback_test.go` `TestHeldNet_RefundedCommissionedSaleIsHeldNetOfDeductionAndReversal`

#### Scenario: A bank payout of held proceeds is refused and records nothing

- **WHEN** a seller whose only proceeds are inside the hold window requests a payout through `RequestPayout`
- **THEN** the call fails with `FAILED_PRECONDITION` as held
- **AND** `ListPayoutHistory` has no new payout and the ledger has no `PAYOUT` entry
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestHold_FreshProceedsCannotBePaidOut`, `contexts/payment/payment/internal/rpc/ledger_integrity_test.go` `TestPayoutRefusalsHeldVsInsufficient`

#### Scenario: Concurrent payouts cannot overdraw the withdrawable amount

- **WHEN** a seller has 100000 withdrawable and a further 500000 held, and sends eight concurrent payouts of
  40000
- **THEN** exactly two succeed and the others fail with `FAILED_PRECONDITION`
- **AND** the balance is 520000
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestHold_ConcurrentPayoutsCannotOverdraw`

#### Scenario: Two partial refunds of a held sale both reduce its held amount

- **WHEN** a seller has a 300000 credit older than the hold window and a 500000 credit written moments ago, the recent
  sale is refunded 200000 and then 100000 with two refund ids, and the seller requests a payout of 300000 and
  then one of 1
- **THEN** the first payout is accepted
- **AND** the second fails with `FAILED_PRECONDITION` as held, because 200000 of the recent sale is still held
- **VERIFIED BY**: `contexts/payment/payment/internal/store/refund_test.go` `TestHold_TwoPartialRefundsOfAHeldSale`

#### Scenario: A refund of a held voucher sale also reduces its held amount by the clawback

- **WHEN** a seller has a 300000 credit older than the hold window and a recent 330000 credit (payment 320000, platform voucher 10000, no commission), the recent sale is refunded in full (deduction -320000, clawback -10000), and the seller requests a payout of 300000 and then one of 1
- **THEN** the first payout is accepted
- **AND** the second fails with `FAILED_PRECONDITION` `insufficient wallet balance` because nothing of the recent sale is held and the balance is 0
- **VERIFIED BY**: `payment` `internal/store` `TestHeldCredits_PlatformVoucherClawbackReducesHeldAmount`

### Requirement: A refund consumes the held amount it was held for

A refund of a sale still inside the hold window SHALL reduce that sale's held amount rather than the seller's
withdrawable money; a refund of a sale past the window SHALL reduce the withdrawable amount.

#### Scenario: A refund of a held sale leaves older proceeds withdrawable

- **WHEN** a seller has a 300000 credit older than the hold window and a 500000 credit written moments ago, and the
  recent sale is refunded in full
- **THEN** a payout of 300000 is accepted
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestHold_RefundOfHeldSaleLeavesOlderProceedsWithdrawable`

#### Scenario: A refund of a sale past the window reduces what can be paid out

- **WHEN** a seller's only credit is a 500000 sale older than the hold window and 200000 of it is refunded
- **THEN** a payout of 300001 fails with `FAILED_PRECONDITION` `insufficient wallet balance` and a payout of
  300000 is accepted
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestHold_RefundPastWindowReducesWithdrawable`

### Requirement: Payout refusals say why without revealing amounts

An amount above the ledger balance SHALL fail with `FAILED_PRECONDITION` and message `insufficient wallet balance`.
An amount within the balance but above the withdrawable amount SHALL fail with `FAILED_PRECONDITION` and message
`amount is held until <instant> (refund window)`, where `<instant>` is an RFC3339 UTC timestamp at which enough held
credits (oldest first) leave the window to cover the amount. Neither message SHALL contain an amount.

#### Scenario: A payout above the balance is refused as insufficient

- **WHEN** a seller with a balance of 500000 requests a payout of 500001
- **THEN** the call fails with `FAILED_PRECONDITION` and message `insufficient wallet balance`
- **VERIFIED BY**: `contexts/payment/payment/internal/rpc/ledger_integrity_test.go` `TestPayoutRefusalsHeldVsInsufficient`

#### Scenario: A held payout names when the amount is released

- **WHEN** a seller whose 500000 credit was written at time T, inside a hold window W, requests a payout of
  100000
- **THEN** the message starts with `amount is held until `, ends with ` (refund window)`, carries an RFC3339 timestamp
  within a few seconds of T + W, and contains neither 100000 nor 500000
- **VERIFIED BY**: `contexts/payment/payment/internal/store/holdback_test.go` `TestHold_MessageNamesReleaseInstantWithoutAmounts`, `contexts/payment/payment/internal/rpc/ledger_integrity_test.go` `TestPayoutRefusalsHeldVsInsufficient`

### Requirement: The hold window is configured and validated at startup

`payment` SHALL read the hold window from `PAYOUT_HOLD_DAYS` (integer days, default 7, valid 0–3650, 0 disables
the hold) unless `PAYOUT_HOLD_WINDOW` (a Go duration, valid 0 to 3650 days) is set, which then takes precedence. Any
invalid value SHALL make `payment` refuse to start with an error naming the key. Both keys SHALL be documented in
the README and `.env.example`.

#### Scenario: An invalid hold window refuses to start

- **WHEN** the `payment` image is started with `PAYOUT_HOLD_DAYS=-1`, with `PAYOUT_HOLD_DAYS=abc`, or with
  `PAYOUT_HOLD_WINDOW=soon`
- **THEN** each container exits non-zero and its log names the offending key

### Requirement: A bank payout request is one store transaction

`RequestPayout` SHALL take the per-seller lock, check the balance and the hold, append the `PAYOUT` ledger debit and insert the `payout_requests` row in one database transaction. A failure at any step SHALL roll the whole transaction back: no ledger entry and no payout request remain. The service SHALL NOT write a compensating `REJECTED` ledger row; the compensation path that reversed a debit after a failed payout insert is removed.

#### Scenario: A failed payout row insert leaves no debit and no compensating row
- **WHEN** the payout-request insert step of `RequestPayout` fails after the ledger debit statement ran
- **THEN** the call returns an error, the seller's ledger has 0 `PAYOUT` entries (no debit, no `REJECTED` reversal) and `payout_requests` has 0 rows for the seller
- **VERIFIED BY**: `payment` `internal/store` `TestRequestPayoutTxRollsBackDebitWhenInsertFails` (Postgres integration)

#### Scenario: A successful request writes the debit and the row together
- **WHEN** a VERIFIED seller with 500000 withdrawable requests a bank payout of 200000
- **THEN** the ledger has exactly one PENDING `PAYOUT` entry of -200000, `payout_requests` has one PENDING row of 200000 linked to it by `ledger_entry_id`, and the balance is 300000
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

`PaymentService.ResolvePayout(payout_id, outcome, reason)` SHALL accept only a principal holding scope `admin` or a SERVICE principal holding scope `payment:write`; a seller or buyer principal SHALL get `PERMISSION_DENIED` and no principal `UNAUTHENTICATED`. `outcome` SHALL be COMPLETED or REJECTED (any other value is `INVALID_ARGUMENT`); `reason` is at most 200 characters and SHALL NOT be blank for REJECTED (`INVALID_ARGUMENT` before the audit write), because the seller reads it. Only a PENDING payout SHALL be resolvable (PROCESSING, and a payout resolved with the other outcome, is `FAILED_PRECONDITION`); an unknown payout SHALL be `NOT_FOUND`. Resolving in one transaction under the seller lock SHALL set the payout row status, record the reason and the resolve time, and move the payout's `PAYOUT` ledger entry out of PENDING: COMPLETED sets the entry COMPLETED; REJECTED sets the entry REJECTED and appends one positive `PAYOUT` entry with status REJECTED and reference `payout-reject:<payout_id>` of the full amount, so the balance is restored. A second resolve with the same outcome SHALL be a no-op success returning the resolved payout with `already_resolved` true and writing nothing to the payout or the ledger; the first resolver and reason are kept. The resolve that moves the payout SHALL answer `already_resolved` false. The REJECTED path SHALL move exactly one PENDING `PAYOUT` entry linked to the payout and SHALL refuse with `FAILED_PRECONDITION`, writing nothing, when no such entry exists. The resolve SHALL run through the audit gate as the admin refund does, recording an audit event with the outcome, and the payout row SHALL store the resolver's fingerprint (never the raw principal id). A refusal because the payout is not PENDING SHALL carry `ErrorInfo` reason `PAYOUT_NOT_PENDING`. The answer SHALL mask the account number of the resolved payout. `ListPayoutHistory` SHALL return `resolution_reason` and `resolved_at` of a resolved payout. The gateway routes the RPC for admins (see `edge-route-policy`).

#### Scenario: Completing a payout moves the row and the ledger entry out of PENDING
- **WHEN** an admin resolves a PENDING payout of 200000 with outcome COMPLETED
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
- **WHEN** one admin resolves a PENDING payout and a second admin resolves it with the same outcome, once for COMPLETED and once for REJECTED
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
- **WHEN** an admin resolves a payout whose status is PROCESSING
- **THEN** the call fails with `FAILED_PRECONDITION` and nothing changes
- **VERIFIED BY**: `payment` `internal/store` `TestResolvePayoutProcessingIsRefused`

#### Scenario: Rejecting a payout without a pending ledger entry is refused
- **WHEN** a PENDING payout whose `ledger_entry_id` is empty or points at no PENDING `PAYOUT` entry is resolved REJECTED
- **THEN** the call fails with `FAILED_PRECONDITION`, no reversal entry exists and the payout still reads PENDING
- **VERIFIED BY**: `payment` `internal/store` `TestResolvePayoutRejectedWithoutPendingEntryIsRefused`

#### Scenario: A resolve is audited and records its resolver
- **WHEN** an admin resolves a PENDING payout with outcome COMPLETED
- **THEN** one audit event for the resolve is recorded through the audit gate and the payout row carries the admin's fingerprint
- **VERIFIED BY**: `payment` `internal/rpc` `TestResolvePayoutIsAuditedWithResolver`

#### Scenario: Payout queue: A rejection without a reason is refused
- **WHEN** an admin resolves a PENDING payout REJECTED with an empty reason, and in another call with a reason of spaces only
- **THEN** both calls fail with `INVALID_ARGUMENT`, no audit event is written and the payout still reads PENDING
- **VERIFIED BY**: `payment` `internal/rpc` `TestResolvePayoutRejectedNeedsAReason`

#### Scenario: Payout queue: The seller reads the outcome in the payout history
- **WHEN** an admin rejects a payout with the reason "Sai số tài khoản" and the seller calls `ListPayoutHistory`
- **THEN** the payout reads REJECTED with that reason and a resolve time, and a PENDING payout has neither
- **VERIFIED BY**: `payment` `internal/rpc` `TestListPayoutHistoryShowsTheResolution`

### Requirement: A payout is completed only while the seller's money covers it

`ResolvePayout` with outcome COMPLETED SHALL be refused with `FAILED_PRECONDITION` and `ErrorInfo` reason `SELLER_BALANCE_SHORT` when the seller's ledger balance minus the money on hold is below 0. The held money is the `held` sum of the payout request rule at the time of the resolve. The check SHALL run under the seller lock in the transaction of the resolve, after the check for a repeat of the same outcome, and a refusal SHALL write nothing to the ledger or the payout row. REJECTED SHALL NOT be subject to this rule.

#### Scenario: Payout queue: A payout whose money was refunded can only be rejected
- **WHEN** a seller with a released credit of 100 requests a payout of 100, the sale is refunded in full, and an admin resolves the payout COMPLETED and then REJECTED
- **THEN** COMPLETED fails with `FAILED_PRECONDITION` reason `SELLER_BALANCE_SHORT` and the payout still reads PENDING, and REJECTED succeeds and the balance is 0
- **VERIFIED BY**: `payment` `internal/payment` `TestResolvePayoutRefusesCompletedAfterTheMoneyWasRefunded` (Postgres integration), `payment` `internal/rpc` `TestResolvePayoutShortBalanceCarriesItsReason`

#### Scenario: Payout queue: A new sale still on hold does not hide the debt
- **WHEN** the same seller also has a new sale of 200 inside the hold window and an admin resolves the payout COMPLETED
- **THEN** the call fails with `FAILED_PRECONDITION` reason `SELLER_BALANCE_SHORT`
- **VERIFIED BY**: `payment` `internal/payment` `TestResolvePayoutHeldSaleDoesNotCoverTheDebt` (Postgres integration)

#### Scenario: Payout queue: Rejecting one payout makes the other one payable
- **WHEN** a seller with a released credit of 100 requests two payouts of 50, 50 of the sale is refunded, and an admin rejects one payout
- **THEN** COMPLETED of the other payout was refused before the rejection and succeeds after it
- **VERIFIED BY**: `payment` `internal/payment` `TestResolvePayoutRejectingOneMakesTheOtherCompletable` (Postgres integration)

#### Scenario: Payout queue: Repeating a completed payout is never refused
- **WHEN** a payout is COMPLETED, the sale is refunded in full afterwards, and the payout is resolved COMPLETED again
- **THEN** the call returns the resolved payout and the ledger does not change
- **VERIFIED BY**: `payment` `internal/payment` `TestResolvePayoutRepeatOfCompletedIsNotChecked` (Postgres integration)

### Requirement: An administrator lists the payouts of one status

`PaymentService.ListPayouts(status, page)` SHALL accept only a principal holding scope `admin`; any other principal SHALL get `PERMISSION_DENIED` and no principal `UNAUTHENTICATED`. `status` SHALL name a payout status, otherwise `INVALID_ARGUMENT`. Rows SHALL be ordered by request time and id, oldest first, 20 per page by default and at most 100. The cursor SHALL name the last row seen, so a payout resolved between two pages neither hides nor repeats another payout; a malformed cursor is `INVALID_ARGUMENT`. Each row SHALL carry the payout, the seller's ledger balance and `can_complete`, which is true exactly when the payout is PENDING and COMPLETED would pass the balance rule. The balances of a page SHALL come from one query for all its sellers. The full account number SHALL be returned only for a PENDING payout; for every other status the server SHALL return a mask that shows at most the last 4 characters.

#### Scenario: Payout queue: Pages stay stable while payouts are resolved
- **WHEN** 5 payouts are PENDING, two of them requested at the same instant, an admin reads a page of 2, the first payout is resolved, and the admin reads the next pages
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
- **WHEN** an admin lists PENDING payouts, completes one with the account number "0123456789" and lists COMPLETED payouts
- **THEN** the PENDING row carries the full number, and the resolve answer and the COMPLETED row carry "******6789"
- **VERIFIED BY**: `payment` `internal/rpc` `TestListPayoutsMasksResolvedAccountNumbers`

#### Scenario: Payout queue: An invalid list request is rejected
- **WHEN** an admin calls `ListPayouts` without a status, with an unknown status, and with a malformed cursor
- **THEN** each call fails with `INVALID_ARGUMENT`
- **VERIFIED BY**: `payment` `internal/rpc` `TestListPayoutsRejectsAnInvalidRequest`
