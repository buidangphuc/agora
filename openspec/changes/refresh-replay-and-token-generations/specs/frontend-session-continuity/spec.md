## MODIFIED Requirements

### Requirement: Middleware silently refreshes an unusable access token

An access token is usable per `isUsableToken()` in `lib/gateway/token-expiry.ts`: `exp` minus a 5 s skew is in the
future, decoded without signature verification. When the `session` cookie is missing or not usable AND `agora_refresh`
is present, the middleware (Node runtime, connect-node client) SHALL call `AuthService.RefreshSession` once.

#### Scenario: S5 Expired access, valid refresh
- **WHEN** a request has an expired `session` cookie and a valid `agora_refresh`
- **THEN** the middleware SHALL call `RefreshSession` exactly once
- **AND** the system SHALL set a new `session` cookie and a rotated `agora_refresh` cookie on the response (same attributes as S1)
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/auth/session_continuity.feature` `S5 Expired access, valid refresh`

#### Scenario: S6 Missing access, valid refresh
- **WHEN** a request has no `session` cookie and a valid `agora_refresh`
- **THEN** the system SHALL behave as S5
- **VERIFIED BY**: `team-frontend/src/middleware.test.ts` `S6: missing session`

#### Scenario: S7 Usable access token (boundary)
- **WHEN** a request carries a usable `session` cookie, with or without `agora_refresh`
- **THEN** the system SHALL make zero `RefreshSession` calls
- **VERIFIED BY**: `team-frontend/src/middleware.test.ts` `S7: usable session (with or without refresh) makes zero refresh calls`

#### Scenario: S8 No refresh cookie
- **WHEN** the `session` cookie is expired or missing and no `agora_refresh` exists
- **THEN** the system SHALL make no `RefreshSession` call
- **AND** the system SHALL keep today's behaviour (stale `session` cleared, anonymous render)
- **VERIFIED BY**: `team-frontend/src/middleware.test.ts` `S8: expired session without refresh cookie clears session, no refresh call`

#### Scenario: S9 Refresh rejected (error)
- **WHEN** `RefreshSession` fails with Unauthenticated (expired, revoked, reused)
- **THEN** the system SHALL delete both `session` and `agora_refresh` in the browser response
- **AND** the system SHALL delete both cookies in the request the render sees
- **AND** the page SHALL render anonymous
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/auth/session_continuity.feature` `S9 Refresh rejected (error) revoked cookie`

#### Scenario: S10 Gateway unavailable (error)
- **WHEN** `RefreshSession` times out after 3 s or fails with any error other than Unauthenticated
- **THEN** the system SHALL render anonymous
- **AND** the system SHALL leave `agora_refresh` and the stale `session` cookie exactly as received
- **AND** the system SHALL NOT retry
- **VERIFIED BY**: `team-frontend/src/middleware.test.ts` `S10: %s renders anonymous, leaves both cookies as received, no retry`

#### Scenario: S11 Empty refresh response (error)
- **WHEN** `RefreshSession` succeeds but returns an empty access token
- **THEN** the system SHALL treat it as S9
- **VERIFIED BY**: `team-frontend/src/middleware.test.ts` (unit; not producible end to end — Clarifications round 2)

#### Scenario: S12 Refresh call carries no bearer (permission)
- **WHEN** the middleware calls `RefreshSession`
- **THEN** the request SHALL carry no `Authorization` header, so the gateway never sees the stale access token
- **VERIFIED BY**: `team-frontend/src/middleware.test.ts` (unit; not producible end to end — Clarifications round 2)

#### Scenario: S19 Grace replay keeps the refresh cookie
- **WHEN** `RefreshSession` succeeds with a non-empty access token and an empty `refresh_token` (a grace replay whose successor the server could not rebuild)
- **THEN** the system SHALL set only the `session` cookie
- **AND** the system SHALL keep the existing `agora_refresh` cookie unchanged
- **VERIFIED BY**: `team-frontend/src/middleware.test.ts` `S19: empty refresh_token sets only session and keeps agora_refresh`

#### Scenario: S27 Grace replay renews the refresh cookie
- **WHEN** the browser still holds the previous refresh token because the response of its rotation was lost, and `RefreshSession` answers the replay with an access token and the same successor `refresh_token`
- **THEN** the system SHALL set the `session` cookie and store the successor in `agora_refresh` (same attributes as S1)
- **AND** the browser SHALL hold the live refresh token of the session again
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/auth/session_continuity.feature` `S27 Grace replay renews the refresh cookie`

#### Scenario: S20 Access token expiring exactly now (boundary)
- **WHEN** a request carries a `session` cookie whose `exp` equals the current time (or is within the 5 s skew) and a valid `agora_refresh`
- **THEN** the system SHALL treat the token as not usable and call `RefreshSession` exactly once
- **VERIFIED BY**: `team-frontend/src/middleware.test.ts` `S20: exp equal to now triggers exactly one refresh`
