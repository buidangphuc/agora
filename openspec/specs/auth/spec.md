# auth Specification

## Purpose
Defines how users are authenticated: `identity` issues RS256 JWTs and publishes its JWKS, the gateway verifies tokens by key id across key rotation, role tokens carry the scopes services check, and login attempts are recorded.

## Requirements

### Requirement: Identity issues RS256 JWTs signed with a private key and a key id

`identity` SHALL sign every issued JWT with the `RS256` algorithm using an RSA **private**
key it alone holds, and SHALL set a `kid` (key id) in the JWT header identifying the signing key.
It SHALL NOT sign with a shared HMAC secret; the `HS256`/`JWT_SECRET` signing path SHALL be
removed. The `Principal{id,type,scopes}` claims and token TTL are unchanged.

#### Scenario: Login issues an RS256 token carrying a kid

- **WHEN** a user logs in successfully through `identity`
- **THEN** the returned JWT header has `alg = RS256` and a non-empty `kid`, and its claims still
  carry `sub`, `name`, `typ`, and `scopes`
- **VERIFIED BY**: `contexts/identity/identity/internal/app/run_test.go` `TestLoginTokenCarriesRS256AndTheConfiguredKID`

#### Scenario: The HS256 shared-secret signing path is gone

- **WHEN** `identity` starts
- **THEN** it requires an RSA private key + `kid` from configuration and does not read or require a
  shared `JWT_SECRET`, and it cannot mint an HS256 token
- **VERIFIED BY**: `contexts/identity/identity/internal/config/config_test.go` `TestRemovedVariablesAreIgnored`

### Requirement: Identity publishes its public keys at a JWKS endpoint

`identity` SHALL expose an unauthenticated HTTP endpoint `GET /.well-known/jwks.json` that
returns a JWKS document — a `keys` array of RSA **public** JWKs (`kty=RSA`, `use=sig`,
`alg=RS256`, each with its `kid`, `n`, `e`). The document SHALL include the key currently used to
sign, and MAY include additional keys to support rotation. It SHALL expose only public key
material (never the private key).

#### Scenario: JWKS serves the active public key

- **WHEN** a client requests `GET /.well-known/jwks.json` from `identity`
- **THEN** the response is a JWKS whose `keys` array contains an RSA public JWK whose `kid` matches
  the `kid` in a freshly issued token, and no private key material is present
- **VERIFIED BY**: `contexts/identity/identity/internal/token/jwt_test.go` `TestJWKSHandlerMethodsAndPaths`

### Requirement: Gateway verifies RS256 tokens against the cached JWKS by kid

`gateway` SHALL verify an incoming bearer JWT by (a) requiring the `RS256` algorithm, (b)
reading the token's `kid`, and (c) matching it to a public key in a JWKS keyset it fetches from
`identity` (`JWKS_URL`) and caches. The gateway SHALL hold no signing secret; the shared
`JWT_SECRET` verification path SHALL be removed. A token that verifies resolves to its
`Principal`; a request with no token resolves to the anonymous principal with `PUBLIC_SCOPES`; a
token that is present but does not verify SHALL be rejected with `Unauthenticated` (HTTP 401) on
every route, public ones included (RFC 6750 §3.1), and never downgraded to anonymous. The forwarded `x-principal-{id,type,scopes}` metadata is unchanged.

#### Scenario: A valid RS256 token from identity is accepted

- **WHEN** a request reaches the gateway with a bearer token freshly issued by `identity`
- **THEN** the gateway verifies it against the JWKS public key matching the token's `kid` and
  forwards the resolved `x-principal-*` metadata to the upstream service
- **VERIFIED BY**: `edge/gateway/internal/token/token_test.go` `TestVerifierAcceptsCurrentKey`, `edge/gateway/internal/edge/bearer_test.go` `TestBearerResolution`

#### Scenario: Gateway rejects a token not signed by a current JWKS key

- **WHEN** a request reaches the gateway with a bearer token whose signature does not match any
  public key currently in the JWKS (e.g. a token whose `kid` is absent from the JWKS, or one signed
  by a key the JWKS does not publish)
- **THEN** the gateway answers `Unauthenticated` (401, with a `WWW-Authenticate: Bearer
  error="invalid_token"` challenge) on public and protected routes alike, and the request is not
  forwarded upstream; the same holds for a malformed, expired or garbage token
- **VERIFIED BY**: `edge/gateway/internal/edge/bearer_test.go` `TestBearerResolution`

#### Scenario: A request without a token is anonymous

- **WHEN** a request reaches the gateway with no `Authorization` bearer
- **THEN** it resolves to the anonymous principal with `PUBLIC_SCOPES`

### Requirement: Gateway honors key rotation via multiple JWKS keys

The JWKS MAY publish more than one key so that keys can be rotated without downtime.
`gateway` SHALL accept a token signed by **any** key currently published in the JWKS, and
SHALL refresh its cached keyset (on a TTL and/or on encountering an unknown `kid`) so that a key
newly rotated into the JWKS becomes usable without redeploying the gateway.

#### Scenario: A token signed by a rotated-in key verifies

- **GIVEN** `identity` has added a new signing keypair, published its public key (a new `kid`)
  in the JWKS alongside the previous key, and begun signing with the new `kid`
- **WHEN** a request reaches the gateway with a token signed by the new `kid`, after the gateway has
  refreshed its cached JWKS
- **THEN** the gateway finds the matching public key in the refreshed JWKS and accepts the token,
  and tokens signed by the still-published previous `kid` also continue to verify
- **VERIFIED BY**: `edge/gateway/internal/token/token_test.go` `TestVerifierAcceptsRotatedInKey`

### Requirement: Role tokens carry the AI and recommendation scopes

Tokens issued to buyer, seller and admin accounts SHALL include `recommendations:read` and `ai:use`. Service-only
scopes (`inventory.write`, `order.read`, `promotion.reserve`, `audit.write`, `features.read`, `features.dataset`)
SHALL NOT be granted to any role.

#### Scenario: A buyer token carries the AI scopes and no service scope

- **WHEN** a buyer logs in through the gateway
- **THEN** the token's scopes include `recommendations:read` and `ai:use` and include none of the service-only scopes
- **VERIFIED BY**: `contexts/identity/identity/internal/authz/scopes_test.go` `TestUserRolesCarryRecommendationsAndAI`, `contexts/identity/identity/internal/authz/coverage_test.go` `TestServiceOnlyScopesGrantedToNoRole`

### Requirement: Login attempts are recorded

A successful login SHALL add a success entry to the user's login history. A wrong password for an existing user SHALL
add a failure entry. An unknown phone number or email address SHALL record nothing and SHALL return the same error as a wrong password.

#### Scenario: Login history shows a failed and a successful attempt

- **WHEN** a user logs in once with a wrong password and then with the right one, and lists their login history through the gateway
- **THEN** the history contains a failure entry followed by a success entry
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/auth_login_events_test.go` `TestLoginRecordsEvents`, `contexts/identity/identity/internal/rpc/session_test.go` `TestSessionHandler_ListLoginHistoryPaginationAndScope`, `contexts/identity/identity/internal/store/login_history_pg_test.go` `TestRecordLoginRoundTripPostgres`

### Requirement: Every user token carries the session it belongs to

Identity SHALL create a session row on every successful login and register and SHALL
sign that session's id into the JWT as the `sid` claim. Service tokens (no user session)
SHALL carry no `sid`. A failure to record the session SHALL fail the login (no token
without a session row).

#### Scenario: Login returns a token bound to a listed session

- **WHEN** a buyer logs in
- **THEN** the token's `sid` equals the id of a session that `ListSessions` returns for
  that buyer

### Requirement: Revoking a session invalidates its token at the gateway

When a user revokes one of their sessions, identity SHALL mark it revoked and, in the
same database transaction, write a `SessionRevoked` event (session id, user id, the
token expiry) to its outbox, relayed to the Kafka topic `identity.events` keyed by user
id. The gateway SHALL consume `identity.events` into an in-memory denylist of revoked
session ids (each entry kept until that token's expiry), replay the topic from the
earliest retained offset on start, and reject a token whose `sid` is denylisted with 401
on every route. The gateway SHALL still verify each token locally (no per-request call
to identity).

#### Scenario: A revoked session's token stops working

- **WHEN** a buyer revokes the session of another device and that device then calls a
  protected RPC with its old token
- **THEN** within 5 s of the revoke the gateway answers 401 for that token, while the
  buyer's current session keeps working

#### Scenario: Revocations survive a gateway restart

- **WHEN** a session is revoked and the gateway is restarted before the token expires
- **THEN** after the restart the revoked token is still rejected with 401

#### Scenario: Expired denylist entries are dropped

- **WHEN** the revoked token's expiry has passed
- **THEN** the gateway no longer holds its denylist entry (the token is rejected as
  expired anyway)
- **VERIFIED BY**: `edge/gateway/internal/revocation/revocation_test.go` `TestRunPrunesExpiredDenylistEntries`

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

### Requirement: Password change and reset revoke sessions

`ChangePassword` SHALL, in the same transaction as the password update, lock the user row, compare the stored password hash with the one that the old password was checked against, revoke every non-revoked session of the user except the session of the calling access token (clearing both refresh hashes) and enqueue one `SessionRevoked` outbox row per revoked session (`session_id`, `user_id`, `expires_at` = now plus the access-token TTL, aggregate = the user id). When the call carries no session id every session SHALL be revoked. `ResetPassword` SHALL revoke every session the same way. Sessions that were already revoked SHALL NOT be emitted again. When the hash differs the call SHALL fail like a wrong old password. A wrong old password or a rolled-back transaction SHALL revoke nothing and enqueue nothing. A login racing the transaction SHALL either be revoked by it or be created after it with the new password.

#### Scenario: Changing the password revokes other sessions and keeps the current one
- **WHEN** a user with sessions A, B and C changes the password from session A
- **THEN** B and C are revoked, refreshing with B's refresh token fails `UNAUTHENTICATED`, A stays active, and exactly two `SessionRevoked` rows exist for B and C in the same transaction as the new hash
- **VERIFIED BY**: `identity` `internal/rpc` `TestChangePasswordRevokesOtherSessionsKeepsCaller`

#### Scenario: The forced-change flow keeps the caller's refresh token
- **WHEN** a user with `must_change_password` changes the password and refreshes with the existing refresh token of the calling session
- **THEN** the refresh succeeds and the new access token carries scope `eval.label`
- **VERIFIED BY**: `identity` `internal/rpc` `TestForcedChange_RefreshDoesNotLiftForcedChange`

#### Scenario: A reset revokes every session
- **WHEN** a user with two active sessions resets the password with a valid token
- **THEN** both sessions are revoked, both refresh tokens fail `UNAUTHENTICATED` and two `SessionRevoked` rows exist
- **VERIFIED BY**: `identity` `internal/store` `TestResetPasswordTxRevokesAllSessionsWithEvents`

#### Scenario: A wrong old password revokes nothing
- **WHEN** `ChangePassword` is called with a wrong old password
- **THEN** the call fails, no session is revoked and no `SessionRevoked` row is written
- **VERIFIED BY**: `identity` `internal/identity` `TestChangePassword_WrongOldPasswordRevokesNothing`

#### Scenario: A failing enqueue rolls the password change back
- **WHEN** enqueueing a `SessionRevoked` row fails
- **THEN** the password hash and every session are unchanged
- **VERIFIED BY**: `identity` `internal/store` `TestUpdatePasswordTxRollsBackWhenEnqueueFails`

#### Scenario: Already revoked sessions are not announced again
- **WHEN** a user has one active and one already revoked session and resets the password
- **THEN** one `SessionRevoked` row is written
- **VERIFIED BY**: `identity` `internal/store` `TestUpdatePasswordTxSkipsAlreadyRevoked`

#### Scenario: A call without a session id revokes all sessions
- **WHEN** the password is changed with no session id in the context
- **THEN** every session of the user is revoked
- **VERIFIED BY**: `identity` `internal/identity` `TestChangePassword_NoCallerSessionRevokesAll`

#### Scenario: A concurrent login never leaves an old-password session alive
- **WHEN** a login runs concurrently with a password change
- **THEN** the login's session is revoked by the change or is created after the change commits
- **VERIFIED BY**: `identity` `internal/store` `TestUpdatePasswordTxSerialisesAgainstCreateSession`

#### Scenario: A password replaced during the call refuses the change
- **WHEN** a second `ChangePassword` commits between the password check of the first one and its update
- **THEN** the first call fails with the same error as a wrong old password, the password of the second call stays valid and its session stays active
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/change_password_race_pg_test.go` `TestChangePasswordThatCheckedAReplacedPasswordIsRefused_Postgres`

### Requirement: An account can hold one confirmed email address

`Register` SHALL accept an optional `email`, and `SetMyEmail` SHALL set or change the address of the calling user after a check of the current password. The service SHALL trim the address, lower-case its domain, and refuse with `INVALID_ARGUMENT` an address longer than 254 characters, with white space, control characters or non-ASCII characters, or without one local part and a domain with a dot. In one transaction it SHALL lock the user row, store the address as `pending_email`, disable the open `VERIFY_EMAIL` mails of the user, and insert one `account_mails` row and one `AccountMailRequested` outbox row. The event SHALL carry a mail id and a purpose, and neither an address nor a token. The confirmed address SHALL stay in force until the new one is confirmed. The address SHALL NOT be unique across accounts, and no call SHALL look an account up by address. A wrong password SHALL return `PERMISSION_DENIED`.

#### Scenario: Account email: A registered address is confirmed through the mailed link
- **WHEN** a visitor registers through the gateway with an address, the mail reaches the mock mailbox and the token of its link is sent to `ConfirmEmail` without a session
- **THEN** `GetMyAccount` shows the address as confirmed and no pending address, a second use of the token is refused, and the logs of `identity` and `notification` hold neither the address nor the token

#### Scenario: Account email: Registration with an address writes one mail and one event without the address
- **WHEN** `Register` is called with an address, once with and once without configured legal versions
- **THEN** the user has the address as `pending_email` and no confirmed address, exactly one `account_mails` row without a token hash exists, and exactly one `AccountMailRequested` row whose payload contains neither the address nor a token
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/account_email_test.go` `TestRegisterWithEmailWritesOneMailAndOneEventWithoutTheAddress`

#### Scenario: Account email: Registration without an address requests no mail
- **WHEN** `Register` is called without an address
- **THEN** the account exists, and no `account_mails` row and no `AccountMailRequested` row is written
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/account_email_test.go` `TestRegisterWithoutEmailRequestsNoMail`

#### Scenario: Account email: An invalid address is refused
- **WHEN** `Register` or `SetMyEmail` receives an address of 255 characters, with a line break, with a second at sign, without a domain dot or with a display name
- **THEN** the call fails `INVALID_ARGUMENT` naming `email`, and no account, mail or event is written
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/account_email_test.go` `TestNormalizeEmail`, `contexts/identity/identity/internal/identity/account_email_test.go` `TestInvalidEmailWritesNothing`

#### Scenario: Account email: A stolen session without the password cannot change the address
- **WHEN** `SetMyEmail` is called with a valid session and a wrong or an empty password
- **THEN** the call fails `PERMISSION_DENIED` or `INVALID_ARGUMENT`, the addresses are unchanged, and no mail and no event is written
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/account_email_test.go` `TestSetMyEmailWithoutThePasswordWritesNothing`, `contexts/identity/identity/internal/rpc/account_email_test.go` `TestAccountEmailErrorCodes`

#### Scenario: Account email: A password that changed during the call refuses the address
- **WHEN** the password hash of the user differs from the one that `SetMyEmail` compared at the moment the user row is locked
- **THEN** the call fails like a wrong password and nothing is written
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestSetPendingEmailRefusesAStalePasswordHash`

#### Scenario: Account email: A failing enqueue rolls everything back
- **WHEN** the `AccountMailRequested` row cannot be enqueued during registration or `SetMyEmail`
- **THEN** the call fails, no account is created, and the pending address and the earlier mails are unchanged
- **VERIFIED BY**: `contexts/identity/identity/internal/store/account_mail_pg_test.go` `TestAccountMailEnqueueFailureRollsBack`

#### Scenario: Account email: The confirmed address stays until the new one is confirmed
- **WHEN** a user with a confirmed address sets another one
- **THEN** `GetMyAccount` returns the old address as confirmed and the new one as pending, and after the confirmation only the new one
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/account_email_test.go` `TestGetMyAccountShowsConfirmedAndPendingEmail`

#### Scenario: Account email: A caller without a user principal cannot set or resend an address
- **WHEN** `SetMyEmail` and `ResendEmailVerification` are called on `identity` with no principal, and with a service principal
- **THEN** the first is `UNAUTHENTICATED` and the second `PERMISSION_DENIED`, and nothing is written
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/account_email_test.go` `TestAccountEmailCallsNeedAUser`

### Requirement: Verification mails are capped per user

`SetMyEmail` and `ResendEmailVerification` SHALL refuse with `RESOURCE_EXHAUSTED` when the newest `VERIFY_EMAIL` mail of the user is younger than 60 seconds, or when 3 such mails were created in the last hour, the one of the registration included. A refused call SHALL write nothing. The count SHALL be taken under the user row lock. `ResendEmailVerification` without a pending address SHALL return `FAILED_PRECONDITION`. A new mail SHALL disable the earlier links of the user.

#### Scenario: Account email: The fourth mail in an hour is refused
- **WHEN** a user asked for 3 mails within an hour, each more than 60 seconds apart, and asks for a fourth
- **THEN** the call fails `RESOURCE_EXHAUSTED` and writes no mail and no event, and a request one hour after the first mail succeeds
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/account_email_test.go` `TestMailCapPerHour`

#### Scenario: Account email: A second mail within 60 seconds is refused
- **WHEN** a user asks for a mail 59 seconds and then 60 seconds after the last one, with 8 concurrent requests at the second moment
- **THEN** the first request fails `RESOURCE_EXHAUSTED` and exactly one of the concurrent ones succeeds
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/account_email_test.go` `TestMailCapPerMinute`

#### Scenario: Account email: Resending without a pending address is refused
- **WHEN** a user without a pending address calls `ResendEmailVerification`
- **THEN** the call fails `FAILED_PRECONDITION` and writes no mail and no event
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/account_email_test.go` `TestResendNeedsAPendingAddress`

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

### Requirement: A new password cancels an unconfirmed address

`ChangePassword` and `ResetPassword` SHALL, in the transaction that stores the new password, clear `pending_email` and disable the open `VERIFY_EMAIL` mails of the user. The confirmed address SHALL stay.

#### Scenario: Account email: An address set with the old password cannot be confirmed after a password change or reset
- **WHEN** somebody who knows the old password sets an address, the owner changes or resets the password, and the earlier link is opened
- **THEN** the confirmation fails, no address is pending, and the confirmed address is unchanged
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/account_email_test.go` `TestNewPasswordCancelsAnUnconfirmedAddress`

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

### Requirement: The gateway routes the email calls and not the call-back

The gateway SHALL forward `SetMyEmail` and `ResendEmailVerification` for signed-in callers with their session id, SHALL refuse them with 401 for anonymous callers, and SHALL forward `ConfirmEmail` for everybody. It SHALL NOT route `AccountMailService`.

#### Scenario: Account email: The gateway forwards the signed-in email calls with the session
- **WHEN** a signed-in user calls `SetMyEmail` and `ResendEmailVerification` through the gateway
- **THEN** `identity` receives each call once with the principal and the session id of the caller
- **VERIFIED BY**: `edge/gateway/internal/edge/auth_account_email_test.go` `TestAccountEmailCallsAreForwardedWithTheSession`

#### Scenario: Account email: An anonymous caller is refused at the edge
- **WHEN** a caller without a token calls `SetMyEmail` and `ResendEmailVerification` through the gateway
- **THEN** both answer 401 and `identity` receives no call
- **VERIFIED BY**: `edge/gateway/internal/edge/auth_account_email_test.go` `TestAccountEmailCallsNeedASession`

#### Scenario: Account email: A link is confirmed at the edge without a session
- **WHEN** a caller without a token calls `ConfirmEmail` through the gateway
- **THEN** `identity` receives the call once, and a refusal by `identity` is not retried
- **VERIFIED BY**: `edge/gateway/internal/edge/auth_account_email_test.go` `TestConfirmEmailIsPublicAtTheEdge`

#### Scenario: Account email: The call-back is not reachable from outside
- **WHEN** an anonymous and a signed-in caller post `AccountMailService/IssueAccountMail` to the gateway with the principal headers of `service-notification`
- **THEN** the gateway answers 404 and `identity` receives no call
- **VERIFIED BY**: `edge/gateway/internal/edge/auth_account_email_test.go` `TestAccountMailIsNotRoutedForSpoofedServicePrincipals`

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
