## ADDED Requirements

### Requirement: Users register with a phone number
`Register` SHALL require a Vietnamese mobile number and SHALL store it in one spelling, E.164 (`+84` and 9 digits that start with 3, 5, 7, 8 or 9). It SHALL accept the number with a leading `0`, `84`, `+84` or `0084` and with spaces, dots, hyphens and parentheses between the digits. Anything else SHALL fail `INVALID_ARGUMENT` with the reason `PHONE_INVALID`. A number that another account has SHALL fail `ALREADY_EXISTS` with the reason `PHONE_TAKEN`; sign-up tells whether a number is registered, and this is accepted. A password over 72 bytes SHALL fail `INVALID_ARGUMENT` in `Register` and in `ChangePassword`. The number is not confirmed by a message.

#### Scenario: Phone login: Every spelling of one number is one account
- **WHEN** a number is written with `0`, `84`, `+84`, `0084`, spaces, dots and hyphens
- **THEN** every spelling gives the same stored number, and normalising a stored number changes nothing
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/login_id_test.go` `TestNormalizePhoneSpellings`, `contexts/identity/identity/internal/identity/login_id_test.go` `TestNormalizePhoneIsIdempotent_Property`

#### Scenario: Phone login: A number that is not a Vietnamese mobile number is refused
- **WHEN** `Register` receives an empty number, a landline, a foreign number, 8 or 10 digits after the prefix, or letters
- **THEN** each call fails `INVALID_ARGUMENT` with the reason `PHONE_INVALID` and creates no account
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/login_id_test.go` `TestNormalizePhoneRefusals`, `contexts/identity/identity/internal/rpc/phone_login_test.go` `TestRegisterRefusesAnInvalidPhone`

#### Scenario: Phone login: One number has one account
- **WHEN** a second visitor registers a number that exists, in another spelling
- **THEN** the call fails `ALREADY_EXISTS` with the reason `PHONE_TAKEN` and creates no account
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/phone_login_test.go` `TestRegisterRefusesATakenPhoneInAnySpelling`

#### Scenario: Phone login: A password over 72 bytes is refused at sign-up and at password change
- **WHEN** `Register` and `ChangePassword` receive a password of 73 bytes, and then one of 72 bytes
- **THEN** the first fails `INVALID_ARGUMENT` and the second succeeds
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/phone_login_test.go` `TestPasswordOver72BytesIsRefused`

### Requirement: Users log in with their phone number or confirmed email address
`Login` SHALL take one identifier: a text with an at sign is an email address, anything else a phone number. An email address SHALL be compared without case and SHALL match only while it is confirmed. A phone number SHALL match in every accepted spelling. A username SHALL NOT exist: no request takes one, and no response or token carries one. The `name` claim SHALL be the display name.

#### Scenario: Phone login: A buyer signs in with the phone number and with the confirmed address
- **WHEN** a buyer signs up with a phone number and an address, confirms the address and signs in with the number in another spelling and with the address in another case
- **THEN** both logins open a session of the same account

#### Scenario: Phone login: An unconfirmed address does not log in
- **WHEN** a user logs in with the pending address and the right password
- **THEN** the call fails with the same error as an unknown account
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/phone_login_test.go` `TestLoginByPhoneAndConfirmedEmailOnly`

### Requirement: Failed logins slow down
`Login` SHALL count failed attempts per identifier, normalised as for the lookup, or trimmed and in lower case when it is neither a phone number nor an address. The row key SHALL be an HMAC of the identifier under a key derived from `REFRESH_TOKEN_HMAC_SECRET` with its own label. A failure more than 15 minutes after the one before SHALL start a new count. The fifth failure and every later one SHALL block the identifier for 1 second, doubling to at most 30 seconds. During a block `Login` SHALL answer `RESOURCE_EXHAUSTED` with the reason `LOGIN_BACKOFF` before it compares a password, and such a call SHALL NOT count or extend the block. A known and an unknown identifier SHALL get the same sequence of answers. A caller address with a successful login of that account in the last 30 days SHALL skip the block. A successful login SHALL delete the row, and a completed password reset SHALL delete the rows of the phone number and the address of the account.

#### Scenario: Login back-off: Known and unknown identifiers get the same answers
- **WHEN** ten wrong passwords in a row are sent for a known phone number, an unknown one and a text that is neither, with the clock standing still
- **THEN** each gets five times `UNAUTHENTICATED` and then `RESOURCE_EXHAUSTED`, and no password is compared during the block
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/login_backoff_test.go` `TestLoginBackoffIsTheSameForUnknownIdentifiers`

#### Scenario: Login back-off: The block doubles and ends
- **WHEN** a wrong password follows the end of each block
- **THEN** the blocks last 1, 2, 4, 8, 16, 30 and 30 seconds, a call during a block changes none of them, and the right password succeeds once a block has ended and clears the count
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/login_backoff_test.go` `TestLoginBackoffDoublesToThirtySeconds`

#### Scenario: Login back-off: Parallel failures are all counted
- **WHEN** 20 failures of one identifier are stored at the same time
- **THEN** the row counts 20
- **VERIFIED BY**: `contexts/identity/identity/internal/store/login_throttle_pg_test.go` `TestRecordLoginFailureCountsParallelFailures`

#### Scenario: Login back-off: The owner signs in from a known address
- **WHEN** an identifier is blocked and the right password comes from an address that signed in to the account 29 days ago, from one that did so 31 days ago and from a new one
- **THEN** only the first signs in
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/login_backoff_test.go` `TestLoginBackoffSkipsAKnownAddress`, `contexts/identity/identity/internal/store/login_throttle_pg_test.go` `TestKnownLoginIPWindow`

#### Scenario: Login back-off: A password reset ends the block
- **WHEN** the phone number and the address of an account are blocked and the owner completes a password reset
- **THEN** both identifiers sign in with the new password at once
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/login_backoff_test.go` `TestPasswordResetEndsTheLoginBackoff`

#### Scenario: Login back-off: The gateway slows a guesser down
- **WHEN** a caller sends wrong passwords for one account through the gateway without a pause
- **THEN** the first answers are `unauthenticated`, a later one is `resource_exhausted`, and the right password signs in once the block has ended
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/login_backoff_test.go` `TestLoginBackoffIsTheSameForUnknownIdentifiers`; `contexts/identity/identity/internal/identity/login_backoff_test.go` `TestLoginBackoffDoublesToThirtySeconds`; `contexts/identity/identity/internal/rpc/phone_login_test.go` `TestLoginBackoffAnswer`; `edge/gateway/internal/edge/auth_login_backoff_test.go` `TestLoginBackoffReachesTheClientAsResourceExhausted`

#### Scenario: Login back-off: Old rows are purged
- **WHEN** the session sweeper runs with rows whose last failure is 23 and 25 hours old
- **THEN** only the older row is gone
- **VERIFIED BY**: `contexts/identity/identity/internal/store/login_throttle_pg_test.go` `TestPurgeLoginThrottle`

## MODIFIED Requirements

### Requirement: Login attempts are recorded

A successful login SHALL add a success entry to the user's login history. A wrong password for an existing user SHALL
add a failure entry. An unknown phone number or email address SHALL record nothing and SHALL return the same error as a wrong password.

#### Scenario: Login history shows a failed and a successful attempt

- **WHEN** a user logs in once with a wrong password and then with the right one, and lists their login history through the gateway
- **THEN** the history contains a failure entry followed by a success entry
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/auth_login_events_test.go` `TestLoginRecordsEvents`, `contexts/identity/identity/internal/rpc/session_test.go` `TestSessionHandler_ListLoginHistoryPaginationAndScope`, `contexts/identity/identity/internal/store/login_history_pg_test.go` `TestRecordLoginRoundTripPostgres`

### Requirement: Login and password reset do not reveal whether an account exists

`Login` for an identifier that is neither a phone number nor an email address, for an unknown one, for an address that is not confirmed, or for an account whose stored password hash is empty, SHALL run one bcrypt comparison against a fixed dummy hash generated at the production cost before returning the same invalid-credentials error as a wrong password, recording nothing. `RequestPasswordReset` SHALL be public and SHALL answer an empty message before any lookup, so neither the content nor the time of the answer depends on the account. It SHALL refuse with `INVALID_ARGUMENT` an identifier that is empty, blank, longer than 256 bytes or contains a NUL character. It SHALL answer an identifier that is neither a phone number nor an email address with the same empty message and drop it. It SHALL put every other identifier on an in-process queue of 1,000 requests; a full queue SHALL answer `RESOURCE_EXHAUSTED` with one message for every identifier. The result of the lookup SHALL never reach the caller, and no log line SHALL contain the identifier. An account SHALL never be locked by failed logins; the back-off below slows them down.

#### Scenario: An unknown username costs one bcrypt comparison
- **WHEN** `Login` is called for a phone number that does not exist, an email address that is not confirmed and a text that is neither
- **THEN** exactly one password comparison runs for each against the dummy hash and every call fails with the same error and message as a wrong password
- **VERIFIED BY**: `identity` `internal/identity` `TestLoginUnknownUsernameRunsDummyCompare`

#### Scenario: A deleted account answers like an unknown username
- **WHEN** `Login` is called for an erased account (empty password hash)
- **THEN** one dummy comparison runs and the error equals the unknown-identifier error
- **VERIFIED BY**: `identity` `internal/identity` `TestLoginToDeletedAccountFailsLikeUnknownUsername`

#### Scenario: A wrong password and a right password are unchanged
- **WHEN** a known user logs in with a wrong and then the right password
- **THEN** a failure entry then a success entry are recorded and the token is issued only for the second
- **VERIFIED BY**: `identity` `internal/identity` `TestLoginRecordsEvents`

#### Scenario: Password reset: An unknown username gets the same answer as a known one and no mail
- **WHEN** a visitor asks through the gateway for a reset for an unknown phone number, for an account whose address is not confirmed and for one with a confirmed address
- **THEN** the three answers are identical, and only the last account gets a reset mail

#### Scenario: Password reset: The answer comes before any lookup and is the same for every account
- **WHEN** `RequestPasswordReset` is called for an unknown phone number, an account without an address, one with an unconfirmed address, a deleted one and one with a confirmed address while the `users` table is locked
- **THEN** every call answers the same empty message while the lock is held, and after its release exactly one reset mail exists, for the last account
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/password_reset_test.go` `TestRequestPasswordResetAnswersBeforeTheLookup`

#### Scenario: Password reset: An unusable username is refused before the queue
- **WHEN** `RequestPasswordReset` is called with an empty identifier, a blank one, one of 257 bytes and one with a NUL character
- **THEN** each call fails `INVALID_ARGUMENT` and looks nothing up, and an identifier of 256 bytes is accepted
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/password_reset_test.go` `TestPasswordResetRequestValidatesTheUsername`, `contexts/identity/identity/internal/rpc/password_reset_test.go` `TestRequestPasswordResetErrorCodes`

#### Scenario: Password reset: A full queue refuses everybody
- **WHEN** 1,000 requests wait and further requests for a known and an unknown identifier arrive
- **THEN** both fail `RESOURCE_EXHAUSTED` with the same message, and a request succeeds again once the worker has taken one
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/password_reset_test.go` `TestPasswordResetQueueIsBounded`, `contexts/identity/identity/internal/rpc/password_reset_test.go` `TestRequestPasswordResetErrorCodes`

#### Scenario: Password reset: The request path logs nothing about the account
- **WHEN** a reset is requested for an unknown and a known identifier with debug logs on
- **THEN** no log line contains a phone number, an address, the user id or the token
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/password_reset_test.go` `TestPasswordResetLogsCarryNoPersonalData`

### Requirement: A worker turns reset requests into capped mails

A lifecycle component SHALL take the queued identifiers one by one and look the account up by its phone number or its confirmed address. For an account that is not deleted, has a confirmed address and got fewer than 3 reset mails in the last hour it SHALL insert, in one transaction under the user row lock, one `account_mails` row with purpose `RESET_PASSWORD` and a life of 15 minutes and one `AccountMailRequested` outbox row. Every other request SHALL end without a trace. A database error SHALL be retried with growing delays, at most 8 attempts, and then dropped. At shutdown the worker SHALL finish the queued requests within 1.5 seconds and drop the rest. The logs SHALL carry the number of dropped requests only. A crash loses the queued requests. Suspended and banned users SHALL get the mail; the login still refuses them.

#### Scenario: Password reset: Only an account with a confirmed address gets a mail
- **WHEN** the worker handles an unknown identifier, a deleted account, one without an address, one with a pending address and accounts with a confirmed address in every other status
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
- **THEN** the worker logs one dropped request without the identifier and goes on
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/password_reset_test.go` `TestPasswordResetWorkerDropsAfterTheLastRetry`

#### Scenario: Password reset: Shutdown finishes the queued requests
- **WHEN** the service stops with queued requests, once with a working and once with a hanging database
- **THEN** the first stop handles every request, and the second gives up after 1.5 seconds and logs the number of dropped requests
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/password_reset_test.go` `TestPasswordResetWorkerDrainsAtShutdown`, `contexts/identity/identity/internal/identity/password_reset_test.go` `TestPasswordResetWorkerStopsWhenTheDatabaseHangs`

### Requirement: The gateway forwards trusted client context for auditing

The gateway SHALL set `x-client-ip` (from the socket address, or from
`X-Forwarded-For` only when the request comes from a configured trusted proxy) and
`x-client-user-agent` (clipped to 256 bytes) on every outgoing gRPC call, overwriting
any inbound value. Services SHALL use them only for audit fields (such as a session's
device and IP) and for the login back-off, where a known address can only skip a delay. They SHALL never
grant access.

#### Scenario: A new session records device and IP

- **WHEN** a buyer logs in from a browser
- **THEN** the session listed on `/account/security` shows that browser's user agent and
  a non-empty IP

#### Scenario: A client cannot spoof the forwarded IP

- **WHEN** an untrusted client sends `X-Forwarded-For: 1.2.3.4` and `x-client-ip: 1.2.3.4`
- **THEN** the recorded session IP is the socket address, not `1.2.3.4`
- **VERIFIED BY**: `edge/gateway/internal/edge/clientctx_test.go` `TestClientContextDirectIgnoresSpoofedHeaders`

### Requirement: A mailed link confirms exactly the address it was sent to

`ConfirmEmail` SHALL be public: the token is the credential. In one transaction it SHALL lock the user row, claim the token with a conditional update (not used, not expired, 24 hours of life), move `pending_email` to `email`, set `email_verified_at`, clear `pending_email`, disable the other open mails of the user and mark the unused password-reset tokens used. An unknown, used, expired or replaced link SHALL get one `INVALID_ARGUMENT` error that does not tell the cases apart, and SHALL change nothing. When another account already has the address confirmed, compared without case, the call SHALL fail `ALREADY_EXISTS` with the reason `EMAIL_TAKEN` and change nothing. The response SHALL NOT contain the address.

#### Scenario: Account email: Concurrent confirmations have one winner
- **WHEN** 8 calls to `ConfirmEmail` with one valid token run at the same time
- **THEN** exactly one succeeds, the other 7 fail, and the address is confirmed once
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestConfirmEmailConcurrentCallsHaveOneWinner`

#### Scenario: Account email: An unknown, used or expired link is refused with one error
- **WHEN** `ConfirmEmail` receives an empty token, an unknown token, a used token, and a token at its expiry
- **THEN** each call fails `INVALID_ARGUMENT` with the same message and the account is unchanged
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestConfirmEmailRefusesUnknownUsedAndExpiredLinks`, `contexts/identity/identity/internal/rpc/account_email_test.go` `TestConfirmEmailIsPublicWithOneError`

#### Scenario: Account email: A link for a replaced address is refused
- **WHEN** a user gets a link for one address, sets another address and then opens the first link
- **THEN** the call fails and neither address is confirmed
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestConfirmEmailRefusesALinkOfAReplacedAddress`

#### Scenario: Account email: A confirmation ends unused password-reset tokens
- **WHEN** a user with an unused password-reset token confirms an address
- **THEN** that token no longer resets the password
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestConfirmEmailEndsUnusedResetTokens`

#### Scenario: Account email: A second account cannot confirm the same address
- **WHEN** two accounts request the same address in different case and both open their links, one after the other and at the same time
- **THEN** exactly one account has the address confirmed and the other call fails `ALREADY_EXISTS` with the reason `EMAIL_TAKEN`
- **VERIFIED BY**: `contexts/identity/identity/internal/store/login_id_pg_test.go` `TestConfirmEmailIsUniqueWithoutCase`
