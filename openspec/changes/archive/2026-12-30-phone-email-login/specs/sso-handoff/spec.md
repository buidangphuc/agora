## MODIFIED Requirements

### Requirement: Peeking at a hand-off code

`identity` SHALL, on public `AuthService.PeekHandoffCode`, return `account_label` and `expires_at`
for a valid code of the given `target_app` whose user is ACTIVE, WITHOUT consuming it, writing audit entries or changing any row. The label SHALL be the display name of the user, or the masked login when there is none. The length check SHALL run before any lookup. Every
invalid code (including a non-ACTIVE account) SHALL return the same fixed `UNAUTHENTICATED` message as redeem.

#### Scenario: Peek returns the username and does not consume
- **WHEN** a fresh seller-target code is peeked 3 times and then redeemed
- **THEN** each peek returns the label of the minting user and `expires_at`, and the redeem still succeeds
- **VERIFIED BY**: `contexts/identity/identity/internal/store/handoff_pg_test.go` `TestHandoffPeekDoesNotConsume`

#### Scenario: Peek writes nothing
- **WHEN** a valid code is peeked
- **THEN** `redeemed_at` stays null and `audit` receives no entry
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/handoff_test.go` `TestPeekReturnsUsername`

#### Scenario: Peek of an invalid code is indistinguishable
- **WHEN** an unknown, used, expired, wrong-target, malformed, revoked-source and non-ACTIVE-account code are each peeked
- **THEN** all responses have the same gRPC code `UNAUTHENTICATED` and the byte-identical message used by redeem
- **VERIFIED BY**: `contexts/identity/identity/internal/identity/handoff_test.go` `TestPeekFailuresIndistinguishable`, `contexts/identity/identity/internal/store/handoff_pg_test.go` `TestHandoffPeekRefusesInvalid`

#### Scenario: Peek of a malformed code does no lookup
- **WHEN** a code of the wrong length is peeked
- **THEN** the fixed `UNAUTHENTICATED` is returned and the store receives no query
- **VERIFIED BY**: `identity` `internal/identity` `TestPeekMalformedNoLookup`

#### Scenario: Peek needs no token
- **WHEN** an anonymous caller peeks a valid code
- **THEN** the call succeeds
- **VERIFIED BY**: `contexts/identity/identity/internal/rpc/handoff_test.go` `TestHandoffPeekAnonymousAllowed`

### Requirement: Gateway exposure

`gateway` SHALL expose `CreateHandoffCode` to authenticated user callers and `PeekHandoffCode` and
`RedeemHandoffCode` as public RPCs the same way as `RefreshSession`, and SHALL NOT retry `RedeemHandoffCode` upstream.

#### Scenario: Redeem needs no token
- **WHEN** a request without an Authorization header calls `RedeemHandoffCode` through the gateway with a valid code
- **THEN** the gateway forwards it and returns the new session result
- **VERIFIED BY**: `edge/gateway/internal/edge/auth_handoff_test.go` `TestAuthForwarderRedeemPublicHandoff`

#### Scenario: Peek needs no token at the gateway
- **WHEN** a request without an Authorization header calls `PeekHandoffCode` through the gateway with a valid code
- **THEN** the gateway forwards it and returns the account label
- **VERIFIED BY**: `edge/gateway/internal/edge/auth_handoff_test.go` `TestAuthForwarderPeekPublicHandoff`, `edge/gateway/internal/edge/bearer_test.go` `TestBearerResolution`

#### Scenario: Mint without a token is refused
- **WHEN** a request without an Authorization header calls `CreateHandoffCode` through the gateway
- **THEN** the gateway returns `UNAUTHENTICATED` and identity receives no call
- **VERIFIED BY**: `edge/gateway/internal/edge/auth_handoff_test.go` `TestAuthForwarderCreateHandoffRequiresToken`

#### Scenario: Redeem is never retried
- **WHEN** identity answers `UNAVAILABLE` to a redeem forwarded by the gateway
- **THEN** identity received exactly one `RedeemHandoffCode` call and the caller gets `UNAVAILABLE`
- **VERIFIED BY**: `gateway` `internal/edge` `TestAuthForwarderRedeemNotRetriedHandoff`
