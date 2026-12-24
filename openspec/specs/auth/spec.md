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
add a failure entry. An unknown username SHALL record nothing and SHALL return the same error as a wrong password.

#### Scenario: Login history shows a failed and a successful attempt

- **WHEN** a user logs in once with a wrong password and then with the right one, and lists their login history through the gateway
- **THEN** the history contains a failure entry followed by a success entry

### Requirement: The admin role is issued the order.admin scope

Tokens issued to an admin account SHALL include `order.admin` in addition to `admin`. Tokens issued to buyer and seller
accounts, and tokens held by service principals, SHALL NOT include `order.admin`.

#### Scenario: An admin token carries order.admin

- **WHEN** the seeded admin logs in through the gateway
- **THEN** the token's scopes include `admin` and `order.admin`
- **VERIFIED BY**: `contexts/identity/identity/internal/authz/scopes_test.go` `TestAdminTokenScopesIncludeAllAdminMarkers`

#### Scenario: Buyer and seller tokens carry no order.admin

- **WHEN** a buyer and a seller each log in through the gateway
- **THEN** neither token's scopes include `order.admin` or `admin`
- **VERIFIED BY**: `contexts/identity/identity/internal/authz/scopes_test.go` `TestOrderAdminIsAdminOnly`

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
device and IP), never for authorization.

#### Scenario: A new session records device and IP

- **WHEN** a buyer logs in from a browser
- **THEN** the session listed on `/account/security` shows that browser's user agent and
  a non-empty IP

#### Scenario: A client cannot spoof the forwarded IP

- **WHEN** an untrusted client sends `X-Forwarded-For: 1.2.3.4` and `x-client-ip: 1.2.3.4`
- **THEN** the recorded session IP is the socket address, not `1.2.3.4`
- **VERIFIED BY**: `edge/gateway/internal/edge/clientctx_test.go` `TestClientContextDirectIgnoresSpoofedHeaders`

### Requirement: The admin role is issued the promotion.admin scope

Tokens issued to an admin account SHALL include `promotion.admin` in addition to `admin` and `order.admin`. Tokens
issued to buyer and seller accounts, and tokens held by service principals, SHALL NOT include `promotion.admin`.

#### Scenario: An admin token carries promotion.admin

- **WHEN** the seeded admin logs in through the gateway
- **THEN** the token's scopes include `admin` and `promotion.admin`
- **VERIFIED BY**: `contexts/identity/identity/internal/authz/scopes_test.go` `TestAdminTokenScopesIncludeAllAdminMarkers`

#### Scenario: Buyer and seller tokens never carry promotion.admin

- **WHEN** a buyer and a seller each log in through the gateway
- **THEN** neither token carries the `promotion.admin` scope or the `admin` scope
- **VERIFIED BY**: `contexts/identity/identity/internal/authz/scopes_test.go` `TestPromotionAdminIsAdminOnly`

### Requirement: Password reset is atomic and single-use

`ResetPassword` SHALL hash the new password first, then in one database transaction claim the token with a conditional update (not used, `expires_at` not before the service clock's now), set the new password hash, clear `must_change_password`, mark every other unused reset token of the same user used and revoke the user's sessions (see "Password change and reset revoke sessions"). Of any number of concurrent calls with the same token exactly one SHALL succeed. A failure after the claim SHALL roll the claim back so the token stays usable. When no row is claimed the call SHALL read the token to return the same distinct errors as before: unknown token, `already used`, `expired`. A new password that fails validation SHALL be refused before the token is touched. Every timestamp of issue, creation and expiry check SHALL come from the service clock.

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

### Requirement: Unknown usernames are indistinguishable at login and password reset

`Login` for an unknown username, or for an account whose stored password hash is empty, SHALL run one bcrypt comparison against a fixed dummy hash generated at the production cost before returning the same invalid-credentials error as a wrong password, recording nothing. `RequestPasswordReset` for an unknown username SHALL return success with `expires_at` 15 minutes after the service clock's now and an empty `reset_token` (also when `PASSWORD_RESET_EXPOSE_TOKEN` is on), create no token row and log no identifier. A lookup error other than not-found SHALL still be returned as an error. An empty username SHALL still return `INVALID_ARGUMENT`. Existing users keep today's behaviour. No account lockout is introduced.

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

#### Scenario: Password reset for an unknown username reports success
- **WHEN** `RequestPasswordReset` is called for a username that does not exist, with token exposure on
- **THEN** the call succeeds with `expires_at` 900 seconds after now, an empty `reset_token`, and no row exists in `password_reset_tokens`
- **VERIFIED BY**: `identity` `internal/rpc` `TestRequestPasswordResetUnknownUserSucceedsWithoutToken`

#### Scenario: Password reset for a known user still issues a token
- **WHEN** `RequestPasswordReset` is called for an existing user with token exposure on
- **THEN** the response carries a non-empty `reset_token` that resets the password once
- **VERIFIED BY**: `identity` `internal/rpc` `TestRequestPasswordResetAndResetPasswordHandler`

#### Scenario: A lookup failure is not masked as success
- **WHEN** the user lookup fails with a database error
- **THEN** `RequestPasswordReset` returns an error, not success
- **VERIFIED BY**: `identity` `internal/identity` `TestIssuePasswordReset_LookupErrorReturned`

#### Scenario: An empty username is refused
- **WHEN** `RequestPasswordReset` is called with an empty or blank username
- **THEN** the call fails `INVALID_ARGUMENT`
- **VERIFIED BY**: `identity` `internal/rpc` `TestRequestPasswordResetEmptyUsernameInvalid`

#### Scenario: The unknown-username path writes no log of the name
- **WHEN** `RequestPasswordReset` runs for an unknown username with log capture on
- **THEN** no captured line contains the username
- **VERIFIED BY**: `identity` `internal/rpc` `TestPasswordResetLogsCarryNoPersonalData`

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

`ConfirmEmail` SHALL be public: the token is the credential. In one transaction it SHALL lock the user row, claim the token with a conditional update (not used, not expired, 24 hours of life), move `pending_email` to `email`, set `email_verified_at`, clear `pending_email`, disable the other open mails of the user and mark the unused password-reset tokens used. An unknown, used, expired or replaced link SHALL get one `INVALID_ARGUMENT` error that does not tell the cases apart, and SHALL change nothing. The response SHALL NOT contain the address.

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

### Requirement: A new password cancels an unconfirmed address

`ChangePassword` and `ResetPassword` SHALL, in the transaction that stores the new password, clear `pending_email` and disable the open `VERIFY_EMAIL` mails of the user. The confirmed address SHALL stay.

#### Scenario: Account email: An address set with the old password cannot be confirmed after a password change or reset
- **WHEN** somebody who knows the old password sets an address, the owner changes or resets the password, and the earlier link is opened
- **THEN** the confirmation fails, no address is pending, and the confirmed address is unchanged
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/account_email_test.go` `TestNewPasswordCancelsAnUnconfirmedAddress`

### Requirement: Only the notification service can turn a mail id into a link token

`AccountMailService.IssueAccountMail` SHALL require the service principal `service-notification` with scope `identity.mail`, which no user role holds. It SHALL lock the user row, mint 32 bytes from the system random source, store only the SHA-256 hash in the `account_mails` row in place of an earlier one, and return the purpose, the user id, the address that is pending at that moment, the raw token and the expiry. For an unknown, used, expired or disabled mail, an erased user or a user without a pending address it SHALL return `FAILED_PRECONDITION` and mint nothing. It SHALL NOT log the address or the token.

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
