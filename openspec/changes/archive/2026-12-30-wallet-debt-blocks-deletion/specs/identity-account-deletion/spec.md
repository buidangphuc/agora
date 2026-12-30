## MODIFIED Requirements

### Requirement: Open obligations block deletion

The system SHALL call `OrderService.GetUserObligations` and `PaymentService.GetPayoutObligations` with its service
principal before scheduling, and SHALL fail with `FAILED_PRECONDITION` naming the blocker category when
`open_buyer_orders`, `open_seller_orders`, `open_returns`, `available_balance`, `held_balance`, `pending_payouts` or
`debt_balance` is non-zero. The system SHALL fail closed with `UNAVAILABLE` when either call errors or exceeds 2 s.

#### Scenario: Open order blocks deletion

- **WHEN** a user with `open_buyer_orders = 1` calls `RequestAccountDeletion` with the correct password
- **THEN** the call fails `FAILED_PRECONDITION` with a message naming open orders and `deletion_requested_at` stays null

#### Scenario: Non-zero wallet balance blocks deletion
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionWalletBalanceBlocks`

- **WHEN** a seller with `available_balance = 50000` calls `RequestAccountDeletion` with the correct password
- **THEN** the call fails `FAILED_PRECONDITION` with a message naming the wallet balance and the message contains no amount

#### Scenario: Pending payout blocks deletion

- **WHEN** a seller with `pending_payouts = 1` and zero balances calls `RequestAccountDeletion` with the correct password
- **THEN** the call fails `FAILED_PRECONDITION` naming pending payouts
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc` `TestRequestAccountDeletionPendingPayoutBlocks`

#### Scenario: Obligations are checked for the caller only

- **WHEN** user A with no obligations calls `RequestAccountDeletion` while user B has an open order
- **THEN** the obligation calls carry A's id from the principal, never B's, and the request succeeds
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionObligationsCheckedForCallerOnly`

#### Scenario: Zero obligations on every counter allows deletion

- **WHEN** both obligation calls return all zeros for the user
- **THEN** the request succeeds and `erase_after` is set
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionZeroObligationsAllows`

#### Scenario: Payment service unreachable fails closed

- **WHEN** `GetPayoutObligations` times out after 2 s
- **THEN** the call fails `UNAVAILABLE` and `deletion_requested_at` stays null
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc` `TestRequestAccountDeletionPaymentTimeoutFailsClosed`

#### Scenario: Order service unreachable fails closed

- **WHEN** `GetUserObligations` returns an error
- **THEN** the call fails `UNAVAILABLE`, `GetPayoutObligations` result is not used and nothing is scheduled
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc` `TestRequestAccountDeletionOrderErrorFailsClosed`

#### Scenario: Wallet debt blocks deletion
- **WHEN** a seller whose sale was paid out and then refunded, so that `debt_balance` is above 0, calls `RequestAccountDeletion` with the correct password
- **THEN** the call fails `FAILED_PRECONDITION` with the reason `WALLET_DEBT` and a message naming the wallet debt without an amount, and nothing is scheduled
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionWalletDebtBlocks`

### Requirement: Sweeper erases due accounts and publishes UserErased

The erasure sweeper SHALL, for every account with `erase_after` at or before now and status other than `deleted`,
first ask the obligation sources (the same checks as at request time: open buyer or seller orders, open returns,
wallet balance, wallet debt, pending payouts) and, only when both report no obligation, run one transaction that enqueues one
`SessionRevoked` outbox row per session that was not already revoked, anonymises the username to `deleted_<random>`,
clears the password hash and roles, deletes the user's addresses, sessions, login history, handoff codes and
password-reset tokens, keeps consent and seller-terms records, sets status `deleted`, clears the deletion
timestamps and inserts one `UserErased` outbox row (key = user id, `roles` = roles held before erasure,
`erased_at` = now). While an obligation exists, or an obligation source is unavailable, the sweeper SHALL skip that
account in the tick, leave the request untouched (timestamps, status, sessions) and re-check it on every later tick
with no cap, auto-cancel or notification; a skipped account SHALL NOT keep other due accounts from being erased.

#### Scenario: Due account is erased
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_deletion_pg_test.go` `TestEraseDueErasesDueAccount`

- **WHEN** the sweeper runs for a user whose `erase_after` is in the past and who has no obligation
- **THEN** the user row has status `deleted`, a username matching `deleted_[0-9a-f]{16}`, an empty password hash, and zero rows remain in addresses, sessions, login history, handoff codes and reset tokens for that id

#### Scenario: UserErased is written in the same transaction

- **WHEN** an account is erased
- **THEN** exactly one outbox row of type `platform.identity.v1.UserErased` exists for the user id with the roles held before erasure, and if the transaction rolls back neither the row nor any deletion remains
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/erasure_sweeper_test.go` `TestEraserDueAccountIsErasedAndPublishesUserErased`; `contexts/identity/identity/internal/store/account_deletion_pg_test.go` `TestEraseDueWritesUserErasedWithErasure`

#### Scenario: Every live session is announced before UserErased

- **WHEN** an account with two live sessions and one already revoked session is erased
- **THEN** two `SessionRevoked` rows exist for the live sessions, ordered before the `UserErased` row of the same aggregate, and none for the already revoked one
- **VERIFIED BY**: `contexts/identity/identity/internal/store` `TestEraseOneEnqueuesSessionRevokedBeforeUserErased`

#### Scenario: Consent and seller-terms proof survive erasure
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_deletion_pg_test.go` `TestEraseDueKeepsConsentAndSellerTermsProof`

- **WHEN** an account with two consent records and a seller-terms acceptance is erased
- **THEN** the same two consent records and the seller-terms acceptance still exist after erasure

#### Scenario: Account not yet due is untouched

- **WHEN** the sweeper runs at `erase_after` minus 1 second
- **THEN** the user row, sessions and addresses are unchanged and no `UserErased` row is written
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_deletion_pg_test.go` `TestEraseDueIgnoresNotYetDue`

#### Scenario: Cancelled account is untouched

- **WHEN** the sweeper runs after the user cancelled and `erase_after` is null
- **THEN** the account is not erased
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_deletion_pg_test.go` `TestEraseDueIgnoresCancelledAccount`

#### Scenario: Sweep is idempotent

- **WHEN** the sweeper runs twice over the same due account, or two replicas run concurrently
- **THEN** exactly one `UserErased` outbox row exists for that user id
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_deletion_pg_test.go` `TestEraseDueIsIdempotent`

#### Scenario: Erasure completes within 72 h of the request

- **WHEN** a user requests deletion at T, has no obligation when the sweeper checks, and the sweeper interval is 1 h
- **THEN** the account is erased no later than T plus 49 h and `UserErased` is published to `identity.events` within that bound, unless an obligation remains, in which case erasure waits until the first tick after it is gone
- **VERIFIED BY**: `contexts/identity/identity/internal/identity` `TestEraserErasureCompletesWithin49HoursOfRequestWithHourlySweeps`

#### Scenario: One failing account does not stop the batch

- **WHEN** erasing one due account fails with a database error
- **THEN** that account is left pending for the next sweep and the other due accounts in the batch are erased
- **VERIFIED BY**: `contexts/identity/identity/internal/identity` `TestEraserOneFailingAccountDoesNotStopBatch`

#### Scenario: An open obligation defers erasure

- **WHEN** a due account has an open order, a wallet balance, a wallet debt, an open return or a pending payout when the sweeper runs
- **THEN** the account is not erased, its `erase_after`, status and sessions are unchanged and no `UserErased` or `SessionRevoked` row is written
- **VERIFIED BY**: `contexts/identity/identity/internal/identity` `TestEraserOpenObligationDefersErasure`

#### Scenario: Erasure proceeds once the obligation is gone

- **WHEN** the obligation of a deferred account clears and the next tick runs
- **THEN** the account is erased and exactly one `UserErased` row exists
- **VERIFIED BY**: `contexts/identity/identity/internal/identity` `TestEraserErasesAfterObligationClears`

#### Scenario: An unreachable obligation source defers erasure

- **WHEN** the order or the payment obligation source returns an error for a due account
- **THEN** the account is not erased, the request stays valid and the next tick checks it again
- **VERIFIED BY**: `contexts/identity/identity/internal/identity` `TestEraserObligationSourceErrorFailsClosed`

#### Scenario: A blocked account does not starve the others

- **WHEN** more blocked due accounts than the batch size precede an unblocked due account
- **THEN** the unblocked account is erased in the same tick
- **VERIFIED BY**: `contexts/identity/identity/internal/identity` `TestEraserBlockedAccountsDoNotStarveOthers`

#### Scenario: Cancellation during deferral wins

- **WHEN** a deferred account is cancelled by its owner before the obligation clears
- **THEN** later ticks do not erase it
- **VERIFIED BY**: `contexts/identity/identity/internal/store` `TestEraseOneRechecksStillDueUnderLock`

#### Scenario: Skips are logged without identifiers

- **WHEN** a tick skips blocked accounts
- **THEN** the tick log carries the skip count and no user id or obligation detail
- **VERIFIED BY**: `contexts/identity/identity/internal/identity` `TestEraserSkipLogCarriesCountOnly`
