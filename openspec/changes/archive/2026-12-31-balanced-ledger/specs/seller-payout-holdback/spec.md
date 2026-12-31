## MODIFIED Requirements

### Requirement: Proceeds are held until the order can no longer be returned

The withdrawable amount SHALL be `max(0, balance - held)`. `balance` SHALL be the ledger sum. `held` SHALL be, for each order without a stored `OrderReturnsClosed`, the sum of all entries of the seller for that order, never below 0 for one order, and then the sum over the orders. It SHALL NOT depend on the kind of an entry, so a compensation is held like a sale, and the debt of one order SHALL NOT free the held money of another. Payouts and plan fees belong to no order and SHALL NOT count. `RequestPayout` SHALL refuse an amount above the withdrawable amount and write nothing, decided in the transaction and under the seller lock that write the payout. No setting SHALL shorten or switch off the hold. The release SHALL be stored by order id, also when no credit of the order exists yet, and a repeated event SHALL change nothing.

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
