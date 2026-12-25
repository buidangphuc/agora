## REMOVED Requirements

### Requirement: Unknown usernames are indistinguishable at login and password reset

**Reason**: `RequestPasswordReset` answers an empty message before any lookup. The expiry, the token in the response, the switch that exposed it and the returned lookup error are gone.

**Migration**: Replaced by "Login and password reset do not reveal whether an account exists" in this capability.

## ADDED Requirements

### Requirement: Login and password reset do not reveal whether an account exists

`Login` for an unknown username, or for an account whose stored password hash is empty, SHALL run one bcrypt comparison against a fixed dummy hash generated at the production cost before returning the same invalid-credentials error as a wrong password, recording nothing. `RequestPasswordReset` SHALL be public and SHALL answer an empty message before any lookup, so neither the content nor the time of the answer depends on the account. It SHALL refuse with `INVALID_ARGUMENT` a username that is empty, blank, longer than 256 bytes or contains a NUL character. It SHALL put every other username on an in-process queue of 1,000 requests; a full queue SHALL answer `RESOURCE_EXHAUSTED` with one message for every username. The result of the lookup SHALL never reach the caller, and no log line SHALL contain the username. No account lockout is introduced.

#### Scenario: An unknown username costs one bcrypt comparison
- **WHEN** `Login` is called for a username that does not exist
- **THEN** exactly one password comparison runs against the dummy hash and the call fails with the same error and message as a wrong password
- **VERIFIED BY**: `identity` `internal/identity` `TestLoginUnknownUsernameRunsDummyCompare`

#### Scenario: A deleted account answers like an unknown username
- **WHEN** `Login` is called for an erased account (empty password hash)
- **THEN** one dummy comparison runs and the error equals the unknown-username error
- **VERIFIED BY**: `identity` `internal/identity` `TestLoginToDeletedAccountFailsLikeUnknownUsername`

#### Scenario: A wrong password and a right password are unchanged
- **WHEN** a known user logs in with a wrong and then the right password
- **THEN** a failure entry then a success entry are recorded and the token is issued only for the second
- **VERIFIED BY**: `identity` `internal/identity` `TestLoginRecordsEvents`

#### Scenario: Password reset: An unknown username gets the same answer as a known one and no mail
- **WHEN** a visitor asks through the gateway for a reset for an unknown username, for an account whose address is not confirmed and for one with a confirmed address
- **THEN** the three answers are identical, and only the last account gets a reset mail

#### Scenario: Password reset: The answer comes before any lookup and is the same for every account
- **WHEN** `RequestPasswordReset` is called for an unknown username, an account without an address, one with an unconfirmed address, a deleted one and one with a confirmed address while the `users` table is locked
- **THEN** every call answers the same empty message while the lock is held, and after its release exactly one reset mail exists, for the last account
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/password_reset_test.go` `TestRequestPasswordResetAnswersBeforeTheLookup`

#### Scenario: Password reset: An unusable username is refused before the queue
- **WHEN** `RequestPasswordReset` is called with an empty username, a blank one, one of 257 bytes and one with a NUL character
- **THEN** each call fails `INVALID_ARGUMENT` and looks nothing up, and a username of 256 bytes is accepted
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/password_reset_test.go` `TestPasswordResetRequestValidatesTheUsername`, `contexts/identity/identity/internal/rpc/password_reset_test.go` `TestRequestPasswordResetErrorCodes`

#### Scenario: Password reset: A full queue refuses everybody
- **WHEN** 1,000 requests wait and further requests for a known and an unknown username arrive
- **THEN** both fail `RESOURCE_EXHAUSTED` with the same message, and a request succeeds again once the worker has taken one
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/password_reset_test.go` `TestPasswordResetQueueIsBounded`, `contexts/identity/identity/internal/rpc/password_reset_test.go` `TestRequestPasswordResetErrorCodes`

#### Scenario: Password reset: The request path logs nothing about the account
- **WHEN** a reset is requested for an unknown and a known username with debug logs on
- **THEN** no log line contains a username, an address, the user id or the token
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/password_reset_test.go` `TestPasswordResetLogsCarryNoPersonalData`

### Requirement: A worker turns reset requests into capped mails

A lifecycle component SHALL take the queued usernames one by one. For an account that is not deleted, has a confirmed address and got fewer than 3 reset mails in the last hour it SHALL insert, in one transaction under the user row lock, one `account_mails` row with purpose `RESET_PASSWORD` and a life of 15 minutes and one `AccountMailRequested` outbox row. Every other request SHALL end without a trace. A database error SHALL be retried with growing delays, at most 8 attempts, and then dropped. At shutdown the worker SHALL finish the queued requests within 1.5 seconds and drop the rest. The logs SHALL carry the number of dropped requests only. A crash loses the queued requests. Suspended and banned users SHALL get the mail; the login still refuses them.

#### Scenario: Password reset: Only an account with a confirmed address gets a mail
- **WHEN** the worker handles an unknown username, a deleted account, one without an address, one with a pending address and accounts with a confirmed address in every other status
- **THEN** only the accounts with a confirmed address get one mail and one event each, and the skipped requests are not retried or logged
- **VERIFIED BY**: `contexts/identity/identity/internal/store/reset_mail_pg_test.go` `TestCreateResetMailSkipsIneligibleAccounts`, `contexts/identity/identity/internal/identity/password_reset_test.go` `TestPasswordResetWorkerDoesNotRetryASkippedAccount`

#### Scenario: Password reset: A user gets at most three reset mails in an hour
- **WHEN** 8 requests for one account run at the same time, and requests arrive at random times
- **THEN** exactly 3 mails are written, confirmation mails do not count, and at any time a request gets a mail exactly when fewer than 3 were written in the hour before it
- **VERIFIED BY**: `contexts/identity/identity/internal/store/reset_mail_pg_test.go` `TestResetMailCapHoldsForConcurrentRequests`, `contexts/identity/identity/internal/store/reset_mail_pg_test.go` `TestResetMailCapCountsASlidingHour_Property`

#### Scenario: Password reset: A database error is retried and does not stop the worker
- **WHEN** the store fails twice for one request and then works
- **THEN** the request is handled at the third attempt and the next request follows
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/password_reset_test.go` `TestPasswordResetWorkerRetriesTransientErrors`

#### Scenario: Password reset: A request that keeps failing is dropped with a count only
- **WHEN** the store fails 8 times for one request
- **THEN** the worker logs one dropped request without the username and goes on
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/password_reset_test.go` `TestPasswordResetWorkerDropsAfterTheLastRetry`

#### Scenario: Password reset: Shutdown finishes the queued requests
- **WHEN** the service stops with queued requests, once with a working and once with a hanging database
- **THEN** the first stop handles every request, and the second gives up after 1.5 seconds and logs the number of dropped requests
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/password_reset_test.go` `TestPasswordResetWorkerDrainsAtShutdown`, `contexts/identity/identity/internal/identity/password_reset_test.go` `TestPasswordResetWorkerStopsWhenTheDatabaseHangs`

### Requirement: The gateway routes the password reset calls

The gateway SHALL forward `RequestPasswordReset` and `ResetPassword` for everybody, once per call, behind the rate limit of the caller address.

#### Scenario: Password reset: The gateway forwards the reset calls without a session
- **WHEN** a caller without a token calls `RequestPasswordReset` and `ResetPassword` through the gateway
- **THEN** `identity` receives each call once, and a refusal by `identity` keeps its code and is not retried
- **VERIFIED BY**: `edge/gateway/internal/edge/auth_password_reset_test.go` `TestPasswordResetIsPublicAtTheEdge`, `contexts/identity/identity/internal/authz/coverage_test.go` `TestAccountEmailRPCClasses`

#### Scenario: Password reset: The reset calls share the rate limit of the caller address
- **WHEN** one address sends more reset calls than its burst
- **THEN** the calls over the burst answer 429 and do not reach `identity`
- **VERIFIED BY**: `edge/gateway/internal/edge/auth_password_reset_test.go` `TestPasswordResetIsRateLimitedPerAddress`

## MODIFIED Requirements

### Requirement: Password reset is atomic and single-use

`ResetPassword` SHALL be public: the token is the credential. It SHALL read the token by its hash and refuse an unknown, used or expired one before it hashes the new password, then in one database transaction claim the token with a conditional update (not used, `expires_at` not before the service clock's now), set the new password hash, clear `must_change_password`, mark every other unused reset token of the same user used, disable the reset mails of the user whose link is not issued yet and revoke the user's sessions (see "Password change and reset revoke sessions"). Of any number of concurrent calls with the same token exactly one SHALL succeed. A failure after the claim SHALL roll the claim back so the token stays usable. When no row is claimed the call SHALL read the token to return the same distinct errors as before: unknown token, `already used`, `expired`. A new password of fewer than 4 or more than 72 bytes SHALL be refused with `INVALID_ARGUMENT` before the token is touched. A password change by the signed-in user SHALL also mark the unused reset tokens of the user used and disable the reset mails whose link is not issued yet, in the transaction that sets the new hash. Every timestamp of issue, creation and expiry check SHALL come from the service clock.

#### Scenario: Concurrent use of one token succeeds once
- **WHEN** 8 calls to `ResetPassword` with the same valid token and different new passwords run concurrently
- **THEN** exactly one returns success, the other 7 fail `already used`, and the stored password verifies only with the winner's password
- **VERIFIED BY**: `identity` `internal/store` `TestResetPasswordTxConcurrentSameTokenOneWinner`

#### Scenario: A failure after the claim leaves the token usable
- **WHEN** the password update or the session revocation fails inside the reset transaction
- **THEN** the call fails, the token row is still unused and the password hash is unchanged
- **VERIFIED BY**: `identity` `internal/store` `TestResetPasswordTxRollsBackClaimOnFailure`

#### Scenario: A used token is refused
- **WHEN** a token that already reset a password is presented again
- **THEN** the call fails `already used` and the password is unchanged
- **VERIFIED BY**: `identity` `internal/identity` `TestResetPassword_UsedTokenRefused`

#### Scenario: Expiry follows the service clock and is inclusive
- **WHEN** a token expiring at T is presented with the service clock at T, and another with the clock at T plus 1 second
- **THEN** the first succeeds and the second fails `expired`, whatever the wall clock reads
- **VERIFIED BY**: `identity` `internal/identity` `TestResetPassword_ExpiryUsesServiceClock`

#### Scenario: Other outstanding tokens die with a successful reset
- **WHEN** a user holds three unused reset tokens and one of them resets the password
- **THEN** the other two fail `already used`
- **VERIFIED BY**: `identity` `internal/store` `TestResetPasswordTxInvalidatesOtherTokens`

#### Scenario: An unknown token changes nothing
- **WHEN** a token that was never issued is presented
- **THEN** the call fails with the existing invalid-token error and no password, token or session changes
- **VERIFIED BY**: `identity` `internal/identity` `TestResetPassword_UnknownTokenChangesNothing`

#### Scenario: A short password does not burn the token
- **WHEN** a valid token is presented with a new password below the minimum length
- **THEN** the call fails `INVALID_ARGUMENT` and the same token still resets with a valid password afterwards
- **VERIFIED BY**: `identity` `internal/identity` `TestResetPassword_ShortPasswordKeepsToken`

#### Scenario: Password reset: A password over 72 bytes is refused and keeps the token
- **WHEN** a valid token is presented with a new password of 73 bytes and then with one of 72 bytes
- **THEN** the first call fails `INVALID_ARGUMENT`, and the second one sets a password that signs in
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/auth_reset_test.go` `TestResetPassword_LongPasswordKeepsToken`, `contexts/identity/identity/internal/rpc/password_reset_test.go` `TestMailedLinkResetsThePasswordOnce`

#### Scenario: Password reset: A password change ends every reset link of the user
- **WHEN** a user has one reset link and one reset mail without a link, and changes the password while signed in
- **THEN** the link fails `already used`, the mail is not deliverable, and a reset link of another user still works
- **VERIFIED BY**: `contexts/identity/identity/internal/store/reset_mail_pg_test.go` `TestUpdatePasswordEndsResetLinks`

#### Scenario: Password reset: A token that cannot reset costs no password hash
- **WHEN** `ResetPassword` is called with an unknown, a used and an expired token
- **THEN** each call fails with its own error and the password hasher does not run, and a live token runs it once
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/password_reset_test.go` `TestResetPasswordHashesOnlyForALiveToken`

#### Scenario: Password reset: A successful reset ends the links that are still on their way
- **WHEN** a user asked for two reset mails, the link of the first one resets the password, and `notification` then asks for the link of the second one
- **THEN** the second mail is not deliverable, and a reset mail of another user still works
- **VERIFIED BY**: `contexts/identity/identity/internal/store/reset_mail_pg_test.go` `TestResetPasswordEndsUnsentResetMails`

### Requirement: Only the notification service can turn a mail id into a link token

`AccountMailService.IssueAccountMail` SHALL require the service principal `service-notification` with scope `identity.mail`, which no user role holds. It SHALL lock the user row, mint 32 bytes from the system random source, store only its SHA-256 hash in place of an earlier one, and return the purpose, the user id, the address, the raw token and the expiry. For `VERIFY_EMAIL` the address SHALL be the one that is pending at that moment and the hash SHALL go to the `account_mails` row. For `RESET_PASSWORD` the address SHALL be the one that is confirmed at that moment and the hash SHALL go to one `password_reset_tokens` row per mail, with the expiry of the mail; a token that was used SHALL NOT be replaced. For an unknown, used, expired or disabled mail, an erased user or a user without the needed address it SHALL return `FAILED_PRECONDITION` and mint nothing. It SHALL NOT log the address or the token.

#### Scenario: Account email: The notification service gets the pending address and a token
- **WHEN** `service-notification` with scope `identity.mail` calls `IssueAccountMail` for an open mail
- **THEN** the answer has the pending address, the user id, the purpose, the expiry of the mail and a token of 43 base64url characters whose SHA-256 hash is the only trace of it in the database
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/account_email_test.go` `TestIssueAccountMailReturnsAddressAndToken`

#### Scenario: Account email: A second issue replaces the first token
- **WHEN** `IssueAccountMail` is called twice for one mail id
- **THEN** the first token can no longer confirm the address and the second one can
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestIssueAccountMailAgainReplacesTheToken`

#### Scenario: Account email: A mail that is no longer valid is not deliverable
- **WHEN** `IssueAccountMail` is called for an unknown, a used, an expired and a disabled mail, for a mail of an erased user and for a user without a pending address
- **THEN** each call fails `FAILED_PRECONDITION` and no token hash is stored
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestIssueAccountMailNotDeliverable`

#### Scenario: Account email: Other callers cannot get a link token
- **WHEN** `IssueAccountMail` is called without a principal, by a user, by `service-notification` without the scope and by another service with the scope
- **THEN** the first call is `UNAUTHENTICATED`, the others are `PERMISSION_DENIED`, and no token is minted
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/account_email_test.go` `TestIssueAccountMailRefusesOtherCallers`, `contexts/identity/identity/internal/authz/account_email_test.go` `TestIdentityMailScopeBelongsToNotificationOnly`

#### Scenario: Password reset: The mailed token has the expiry of the mail and resets the password once
- **WHEN** a reset mail is requested, `service-notification` asks for its link 10 minutes later, and the link is used
- **THEN** the token expires 15 minutes after the request and not after the call, it resets the password once and revokes the sessions, and it cannot confirm an address
- **VERIFIED BY**: `contexts/identity/identity/internal/store/reset_mail_pg_test.go` `TestIssuedResetMailCarriesOneToken`, `contexts/identity/identity/internal/rpc/password_reset_test.go` `TestMailedLinkResetsThePasswordOnce`

#### Scenario: Password reset: A second delivery of one mail replaces its token and never revives a used one
- **WHEN** `IssueAccountMail` is called twice for one reset mail, the second token resets the password, and the mail is delivered a third time
- **THEN** the first token is unknown, the link of another reset mail stays valid until the reset, the third call is not deliverable and the used token stays used
- **VERIFIED BY**: `contexts/identity/identity/internal/store/reset_mail_pg_test.go` `TestIssueResetMailAgainReplacesTheToken`

#### Scenario: Password reset: A reset mail that is no longer valid is not deliverable
- **WHEN** `IssueAccountMail` is called for a reset mail 15 minutes after its request, for a user whose address is only pending and for a deleted user
- **THEN** each call fails `FAILED_PRECONDITION` and no token is stored
- **VERIFIED BY**: `contexts/identity/identity/internal/store/reset_mail_pg_test.go` `TestIssueResetMailNotDeliverable`

#### Scenario: Password reset: The mail goes to the address that is confirmed at that moment
- **WHEN** a user has a confirmed and a pending address, and the confirmed one changes between two deliveries of one reset mail
- **THEN** each delivery gets the address that is confirmed at that moment and never the pending one
- **VERIFIED BY**: `contexts/identity/identity/internal/store/reset_mail_pg_test.go` `TestIssueResetMailReadsTheConfirmedAddress`
