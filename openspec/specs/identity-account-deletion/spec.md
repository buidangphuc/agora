# identity-account-deletion Specification

## Purpose
Lets a user request and cancel the deletion of their account, blocks it while obligations are open, and erases the account when the waiting time ends.

## Requirements

### Requirement: Request account deletion with password re-authentication

`PrivacyService.RequestAccountDeletion` SHALL accept a USER principal only, take the user id from the principal,
verify `password` against the stored hash, check open obligations, and then set `deletion_requested_at` to now and
`erase_after` to now plus the cancel window (48 h by default). The transaction that schedules the deletion SHALL lock the user
row and compare the stored password hash with the one that the password was checked against. When the hash differs the call SHALL
fail like a wrong password, and SHALL schedule nothing and revoke no session, also when a deletion is already pending. The system SHALL reject an anonymous caller with
`UNAUTHENTICATED` and a service principal with `PERMISSION_DENIED`.

#### Scenario: Buyer with no obligations schedules deletion

- **WHEN** a signed-in buyer with no open orders, returns, balance or payouts calls `RequestAccountDeletion` with the correct password
- **THEN** the response carries `erase_after` equal to the request time plus 48 h (within 5 s) and `GetAccountDeletionStatus` returns `pending = true` with the same `erase_after`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionBuyerWithNoObligationsSchedules`

#### Scenario: Wrong password schedules nothing

- **WHEN** a signed-in user calls `RequestAccountDeletion` with a wrong password
- **THEN** the call fails `PERMISSION_DENIED`, `deletion_requested_at` stays null and no obligation RPC is called
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionWrongPasswordSchedulesNothing`

#### Scenario: Empty password is rejected

- **WHEN** a signed-in user calls `RequestAccountDeletion` with an empty password
- **THEN** the call fails `INVALID_ARGUMENT` and nothing is scheduled
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionEmptyPasswordRejected`

#### Scenario: Anonymous caller is unauthenticated

- **WHEN** a caller without a token calls `RequestAccountDeletion` through the gateway
- **THEN** the call fails `UNAUTHENTICATED` and no row changes
- **VERIFIED BY**: `edge/gateway/internal/edge/privacy_deletion_test.go` `TestIdentityAccountDeletionAnonymousRequestIsRejectedAtTheEdge`

#### Scenario: Service principal is denied

- **WHEN** a service principal calls `RequestAccountDeletion` directly on `identity`
- **THEN** the call fails `PERMISSION_DENIED` and no row changes
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionServicePrincipalDenied`

#### Scenario: Repeated request keeps the first deadline

- **WHEN** a user with deletion already pending calls `RequestAccountDeletion` again with the correct password
- **THEN** the response returns the original `erase_after` unchanged
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionRepeatedKeepsFirstDeadline`, `contexts/identity/identity/internal/store/account_deletion_pg_test.go` `TestScheduleDeletionKeepsFirstDeadline`

#### Scenario: A password replaced during the deletion request refuses it

- **WHEN** a `ChangePassword` of the same user commits between the password check of a `RequestAccountDeletion` and its write
- **THEN** the call fails with the same error as a wrong password, a pending deletion is neither created nor changed, and the session that changed the password stays active
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/account_deletion_password_race_pg_test.go` `TestDeletionRequestThatCheckedAReplacedPasswordIsRefused_Postgres`

### Requirement: Open obligations block deletion

The system SHALL call `OrderService.GetUserObligations` and `PaymentService.GetPayoutObligations` with its service
principal before scheduling, and SHALL fail with `FAILED_PRECONDITION` naming the blocker category when
`open_buyer_orders`, `open_seller_orders`, `open_returns`, `open_refunds`, `available_balance`, `held_balance`, `pending_payouts` or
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

#### Scenario: An open refund blocks deletion

- **WHEN** a user with `open_refunds = 1` and nothing else calls `RequestAccountDeletion` with the correct password
- **THEN** the call fails `FAILED_PRECONDITION` with the reason `OPEN_REFUNDS`, nothing is scheduled, and the buyer app says "còn khoản hoàn tiền chưa xong"
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionOpenRefundBlocks`, `apps/buyer/src/features/privacy/actions.test.ts` `names an open refund as the reason`

### Requirement: Scheduling revokes other sessions

When deletion is scheduled the system SHALL revoke every session of the user except the session of the calling
access token, in the same transaction as setting the timestamps, and SHALL enqueue one `SessionRevoked` outbox row
(`session_id`, `user_id`, `expires_at` = now plus the access-token TTL) per session it revoked in that transaction.
A repeated request that changes nothing SHALL enqueue nothing.

#### Scenario: Other sessions are revoked, current stays

- **WHEN** a user with three active sessions schedules deletion from session A
- **THEN** sessions B and C are revoked, session A stays active, and refreshing with B's refresh token fails `UNAUTHENTICATED`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc` `TestRequestAccountDeletionOtherSessionsRevokedCurrentStays`

#### Scenario: Failed scheduling revokes nothing

- **WHEN** scheduling fails with `FAILED_PRECONDITION` because of an open order
- **THEN** all three sessions stay active and no `SessionRevoked` row is written
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestRequestAccountDeletionFailedSchedulingRevokesNothing`

#### Scenario: Each revoked session is announced

- **WHEN** a user with three active sessions schedules deletion from session A
- **THEN** exactly two `SessionRevoked` rows exist, for B and C, written in the transaction that set the timestamps, and none for A
- **VERIFIED BY**: `contexts/identity/identity/internal/store` `TestScheduleDeletionEnqueuesSessionRevokedPerRevokedSession`

#### Scenario: A repeated request announces nothing

- **WHEN** the same user schedules deletion again while it is already pending
- **THEN** no new `SessionRevoked` row is written
- **VERIFIED BY**: `contexts/identity/identity/internal/store` `TestScheduleDeletionRepeatEnqueuesNothing`

#### Scenario: Rolled-back scheduling leaves no event

- **WHEN** the schedule transaction rolls back
- **THEN** no outbox row exists for the user and no session is revoked
- **VERIFIED BY**: `contexts/identity/identity/internal/store` `TestScheduleDeletionRollbackLeavesNoOutboxRow`

### Requirement: Cancel deletion before erase_after

`PrivacyService.CancelAccountDeletion` SHALL clear `deletion_requested_at` and `erase_after` for the calling user
while deletion is pending and no erasure has happened.

#### Scenario: Cancel within the window

- **WHEN** a user with pending deletion calls `CancelAccountDeletion`
- **THEN** `GetAccountDeletionStatus` returns `pending = false` and the sweeper does not erase the account at the former `erase_after`

#### Scenario: Cancel with nothing pending is rejected

- **WHEN** a user with no pending deletion calls `CancelAccountDeletion`
- **THEN** the call fails `FAILED_PRECONDITION`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestCancelAccountDeletionNothingPendingRejected`, `contexts/identity/identity/internal/store/account_deletion_pg_test.go` `TestCancelDeletionNothingPendingIsRejected`

#### Scenario: Anonymous cancel is unauthenticated

- **WHEN** a caller without a token calls `CancelAccountDeletion`
- **THEN** the call fails `UNAUTHENTICATED`
- **VERIFIED BY**: `edge/gateway/internal/edge/privacy_deletion_test.go` `TestIdentityAccountDeletionAnonymousRequestIsRejectedAtTheEdge`

#### Scenario: A user cannot cancel another user's deletion

- **WHEN** user B calls `CancelAccountDeletion` while only user A has deletion pending
- **THEN** the call fails `FAILED_PRECONDITION` and user A's `erase_after` is unchanged
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestCancelAccountDeletionCannotCancelAnotherUsers`

### Requirement: Deletion status reflects the caller's own state

`PrivacyService.GetAccountDeletionStatus` SHALL return `pending` and `erase_after` for the calling user only.

#### Scenario: Status with nothing pending

- **WHEN** a user who never requested deletion calls `GetAccountDeletionStatus`
- **THEN** the response has `pending = false` and no `erase_after`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_deletion_test.go` `TestGetAccountDeletionStatusNothingPending`

#### Scenario: Status with pending deletion

- **WHEN** a user with pending deletion calls `GetAccountDeletionStatus`
- **THEN** the response has `pending = true` and the stored `erase_after`

#### Scenario: Anonymous status is unauthenticated

- **WHEN** a caller without a token calls `GetAccountDeletionStatus`
- **THEN** the call fails `UNAUTHENTICATED`
- **VERIFIED BY**: `edge/gateway/internal/edge/privacy_deletion_test.go` `TestIdentityAccountDeletionAnonymousRequestIsRejectedAtTheEdge`

### Requirement: Sweeper erases due accounts and publishes UserErased

The erasure sweeper SHALL, for every account with `erase_after` at or before now and status other than `deleted`,
first ask the obligation sources (the same checks as at request time: open buyer or seller orders, open returns,
wallet balance, wallet debt, pending payouts) and, only when both report no obligation, run one transaction that enqueues one
`SessionRevoked` outbox row per session that was not already revoked, clears the phone number, the addresses, the display name, the password hash and the roles, deletes the user's addresses, sessions, login history, handoff codes and
password-reset tokens, keeps consent and seller-terms records, sets status `deleted`, clears the deletion
timestamps and inserts one `UserErased` outbox row (key = user id, `roles` = roles held before erasure,
`erased_at` = now). While an obligation exists, or an obligation source is unavailable, the sweeper SHALL skip that
account in the tick, leave the request untouched (timestamps, status, sessions) and re-check it on every later tick
with no cap, auto-cancel or notification; a skipped account SHALL NOT keep other due accounts from being erased.

#### Scenario: Due account is erased

- **WHEN** the sweeper runs for a user whose `erase_after` is in the past and who has no obligation
- **THEN** the user row has status `deleted`, no phone number, email address or display name, an empty password hash, and zero rows remain in addresses, sessions, login history, handoff codes and reset tokens for that id
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_deletion_pg_test.go` `TestEraseDueErasesDueAccount`

#### Scenario: UserErased is written in the same transaction

- **WHEN** an account is erased
- **THEN** exactly one outbox row of type `platform.identity.v1.UserErased` exists for the user id with the roles held before erasure, and if the transaction rolls back neither the row nor any deletion remains
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/erasure_sweeper_test.go` `TestEraserDueAccountIsErasedAndPublishesUserErased`; `contexts/identity/identity/internal/store/account_deletion_pg_test.go` `TestEraseDueWritesUserErasedWithErasure`

#### Scenario: Every live session is announced before UserErased

- **WHEN** an account with two live sessions and one already revoked session is erased
- **THEN** two `SessionRevoked` rows exist for the live sessions, ordered before the `UserErased` row of the same aggregate, and none for the already revoked one
- **VERIFIED BY**: `contexts/identity/identity/internal/store` `TestEraseOneEnqueuesSessionRevokedBeforeUserErased`

#### Scenario: Consent and seller-terms proof survive erasure

- **WHEN** an account with two consent records and a seller-terms acceptance is erased
- **THEN** the same two consent records and the seller-terms acceptance still exist after erasure
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_deletion_pg_test.go` `TestEraseDueKeepsConsentAndSellerTermsProof`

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

### Requirement: Deleted accounts cannot sign in

`Login`, `Refresh` and handoff exchange SHALL refuse an account with status `deleted` exactly like an unknown
user, and scopes for status `deleted` SHALL be empty.

#### Scenario: Login to an erased account fails

- **WHEN** someone calls `Login` with the former phone number and former password of an erased account
- **THEN** the call fails with the same code and message as an unknown phone number
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/deleted_account_test.go` `TestLoginToDeletedAccountFailsLikeUnknownUsername`, `contexts/identity/identity/internal/store/account_deletion_pg_test.go` `TestErasedUsernameIsNotFoundByLookup`

#### Scenario: Former username is not reusable by lookup

- **WHEN** a visitor registers the former phone number of an erased account
- **THEN** Register succeeds because the erased account no longer has it
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_deletion_pg_test.go` `TestErasedUsernameIsNotFoundByLookup`

#### Scenario: Pending deletion does not block sign-in

- **WHEN** a user with pending deletion calls `Login` with the correct password
- **THEN** Login succeeds so the user can cancel
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/deleted_account_test.go` `TestPendingDeletionDoesNotBlockSignIn`

### Requirement: Gateway routes the lifecycle RPCs for signed-in users

`gateway` SHALL forward `RequestAccountDeletion`, `CancelAccountDeletion` and `GetAccountDeletionStatus` to
`identity` for signed-in users and SHALL answer 501 for `OrderService.GetUserObligations` and
`PaymentService.GetPayoutObligations`.

#### Scenario: Signed-in user reaches the RPC

- **WHEN** a signed-in user posts `GetAccountDeletionStatus` through the gateway
- **THEN** the gateway returns 200 with the status body

#### Scenario: Anonymous deletion request is rejected at the edge

- **WHEN** a request without a token posts `RequestAccountDeletion` through the gateway
- **THEN** the gateway returns 401 and `identity` receives no call
- **VERIFIED BY**: `edge/gateway/internal/edge/privacy_deletion_test.go` `TestIdentityAccountDeletionAnonymousRequestIsRejectedAtTheEdge`

#### Scenario: Internal obligation RPCs are not exposed

- **WHEN** any caller posts `GetUserObligations` or `GetPayoutObligations` through the gateway
- **THEN** the gateway returns 501
- **VERIFIED BY**: `edge/gateway/internal/edge` `TestObligationRPCsAreNotRoutedAtTheGateway`

### Requirement: Deletion logs carry no personal data

The system SHALL NOT log raw user ids, usernames, passwords or addresses in the deletion and erasure paths.

#### Scenario: Erasure logs counts only

- **WHEN** the sweeper erases an account
- **THEN** captured log output contains no raw user id, former username or password and does contain the erased count
- **VERIFIED BY**: `contexts/identity/identity/internal/identity` `TestErasureLogsCountsOnly`

#### Scenario: A failed erasure logs no personal data

- **WHEN** erasing an account fails with a database error
- **THEN** the error log line contains no raw user id and no former username
- **VERIFIED BY**: `contexts/identity/identity/internal/identity` `TestFailedErasureLogsNoPersonalData`

### Requirement: An erased account keeps no email address

The erasure transaction SHALL clear `email`, `pending_email` and `email_verified_at` and delete the `account_mails` rows of the user.

#### Scenario: Account email: The address of an erased account is gone from both databases
- **WHEN** an account with a confirmed address and a pending address is erased
- **THEN** neither address is found in `identity_db` or `notification_db`, and no `account_mails` or `mock_mails` row of the user remains
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestNoTableHoldsTheAddressesOfAnErasedUser`; `contexts/messaging/notification/internal/store/mock_mails_pg_test.go` `TestNoTableHoldsTheMailAddressOfAnErasedUser`; `contexts/messaging/notification/internal/app/account_mail_test.go` `TestErasureKeepsMovingWhileMailFails`

#### Scenario: Account email: Erasure removes the address of that user only
- **WHEN** one of two users with a confirmed address, a pending address and an open mail is erased
- **THEN** the three columns of the erased user are null, no mail row of that user exists, and the other user is not changed
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestEraseOneRemovesTheEmailAddress`

### Requirement: No session starts after the erasure

The session insert of `Login` and `RedeemHandoffCode` SHALL read the status of the user under the row lock (`FOR SHARE`) and SHALL insert nothing when it is `deleted`. The caller SHALL get the answer for an unknown username or an unknown code, and `Login` SHALL NOT record the attempt in the login history.

#### Scenario: A login that overlaps the erasure gets no session
- **WHEN** an erasure commits between the password check of a `Login` and its session insert
- **THEN** the login fails with the same code and message as an unknown username, no session or token is issued and no login history is recorded
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/login_erased_race_test.go` `TestLoginToAnAccountErasedMeanwhileFailsLikeUnknownAndRecordsNothing`, `contexts/identity/identity/internal/store/session_erased_user_pg_test.go` `TestNoSessionIsCreatedForAnErasedUser_Postgres`

#### Scenario: A hand-off redeem that overlaps the erasure gets no session
- **WHEN** an erasure commits while a `RedeemHandoffCode` waits for the user row, or before its session insert
- **THEN** the call fails with the same code and message as an unknown code and no session or token is issued
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/login_erased_race_test.go` `TestRedeemForAnAccountErasedMeanwhileIsRefused`, `contexts/identity/identity/internal/identity/redeem_lock_order_pg_test.go` `TestRedeemThatWaitsForTheErasureAnswersLikeAnUnknownCode_Postgres`

### Requirement: No call stores data for an erased account

Every call that stores data for an existing user SHALL lock the user row before any other row of that user and SHALL store nothing when the status is `deleted`: `CreateAddress`, `UpdateAddress` and `SetDefaultAddress` when they change the default, `RecordConsent`, `CreateHandoffCode`, `RequestAccountDeletion`, `ChangePassword`, the login history and the reset mails. The caller SHALL get `NOT_FOUND`, except that a reset request of the worker SHALL end like one for an unknown username and a login whose history entry is not stored SHALL keep its own answer.

#### Scenario: A write that waits for the erasure stores nothing
- **WHEN** an address, a consent, a hand-off code, a password reset mail, a login history entry or a new deletion request of a user is written while the erasure of that user commits
- **THEN** the write is refused as not found and no row or deletion date is stored for the erased account
- **VERIFIED BY**: `contexts/identity/identity/internal/store/erased_user_writes_pg_test.go` `TestAWriteThatWaitsForTheErasureStoresNothing_Postgres`

#### Scenario: A consent for an erased account is not found
- **WHEN** a session that is still accepted calls `RecordConsent` after the erasure
- **THEN** the call returns `NOT_FOUND`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/privacy_erased_consent_test.go` `TestRecordConsentOfAnErasedAccountIsNotFound`

#### Scenario: A password change that overlaps the erasure stores no hash
- **WHEN** an erasure commits between the password check of `ChangePassword` and its update
- **THEN** the call returns `NOT_FOUND` and the password hash of the account stays empty
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/change_password_race_pg_test.go` `TestChangePasswordOfAnAccountErasedMeanwhileStoresNoHash_Postgres`

### Requirement: A work account cannot ask for its deletion

`RequestAccountDeletion` SHALL refuse an account with the role `staff` or `admin` with `FAILED_PRECONDITION`, decided under the lock of the user row, and SHALL store and audit nothing. Cancelling a request that is already pending SHALL stay possible; for these roles, read from the account and not from the token, it SHALL be audited as before. The erasure of a pending request SHALL leave an account with the role `admin` pending while no other active owner without a pending deletion exists.

#### Scenario: Work account deletion: Refused
- **WHEN** a member without a group and the only owner ask with the right password
- **THEN** both fail with `FAILED_PRECONDITION`, no deletion is pending and no session is revoked
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_deletion_test.go` `TestAWorkAccountCannotAskForItsDeletion`; `contexts/identity/identity/internal/store/staff_protect_pg_test.go` `TestAWorkAccountIsNotScheduledForDeletion`

#### Scenario: Work account deletion: Cancel
- **WHEN** an owner with a pending request from before cancels it
- **THEN** the deletion is off and the audit log has `account.deletion_cancel`
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/staff_deletion_test.go` `TestAnOwnerCancelsAnOldRequest`

#### Scenario: Work account deletion: Last owner
- **WHEN** the request of the only owner falls due
- **THEN** the account is not erased and the request stays pending
- **VERIFIED BY**: `contexts/identity/identity/internal/store/staff_owner_pg_test.go` `TestTheLastOwnerIsNotErased`
