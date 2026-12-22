# frontend-session-client-context Specification

## Purpose
Session refresh and revoke calls from the frontend forward the user's own IP and user agent to identity, like login does.

## Requirements

### Requirement: Refresh and revoke carry the browser's client context

`refreshSession()` and the revoke calls (`revokeOwnSession()`, `sessions.ts revokeSession()`) SHALL send
`X-Forwarded-For` and `User-Agent` derived by `clientContextFrom(headers)` of the inbound browser request, exactly as
login and register do. The IP SHALL be the entry `TRUSTED_PROXY_HOPS` from the right of the inbound
`X-Forwarded-For`, never the leftmost; invalid values SHALL be omitted. `listSessions` and `listLoginHistory` SHALL carry
the `X-Forwarded-For` client IP like every other gateway call (see the requirement that every gateway call carries the
client IP) but SHALL NOT carry the `User-Agent` of the browser.

#### Scenario: Session client context: middleware refresh forwards IP and UA
- **WHEN** the middleware refreshes an expired access token for a request with `X-Forwarded-For: 203.0.113.9` (one trusted hop) and `User-Agent: AgoraTest/2`
- **THEN** the `RefreshSession` request to the gateway SHALL carry `X-Forwarded-For: 203.0.113.9` and `User-Agent: AgoraTest/2`
- **AND** it SHALL carry no `Authorization` header
- **VERIFIED BY**: `team-frontend/src/lib/gateway/refresh.test.ts` and `team-frontend/src/middleware.test.ts` (unit; the container-to-gateway headers are not observable from the browser)

#### Scenario: Session client context: logout refresh and revoke forward IP and UA
- **WHEN** `logoutAction` runs with an expired `session` cookie and a valid `agora_refresh`, from a request with `X-Forwarded-For: 203.0.113.9` and `User-Agent: AgoraTest/2`
- **THEN** both the `RefreshSession` call and the following `RevokeSession` call SHALL carry `X-Forwarded-For: 203.0.113.9` and `User-Agent: AgoraTest/2`
- **AND** the `RevokeSession` call SHALL carry the refreshed access token as bearer
- **VERIFIED BY**: `team-frontend/src/features/auth/actions.test.ts` (unit)

#### Scenario: Session client context: revoke another device forwards IP and UA
- **WHEN** a signed-in user revokes one of their sessions from the sessions page
- **THEN** the `RevokeSession` request SHALL carry the user's `X-Forwarded-For` and `User-Agent` and a bearer token
- **AND** the `ListSessions` request from the same page SHALL carry the same `X-Forwarded-For` but no browser `User-Agent`
- **VERIFIED BY**: `team-frontend/src/lib/gateway/sessions.test.ts` (unit)

#### Scenario: Session client context: spoofed leftmost X-Forwarded-For is ignored (permission)
- **WHEN** a browser sends `X-Forwarded-For: 6.6.6.6` and the trusted proxy appends the real peer, giving `6.6.6.6, 198.51.100.4` with `TRUSTED_PROXY_HOPS=1`
- **THEN** the forwarded IP SHALL be `198.51.100.4`
- **AND** WHEN the chain has fewer entries than the hop count, or the selected entry is not an IP, THE SYSTEM SHALL forward no `X-Forwarded-For`
- **VERIFIED BY**: `team-frontend/src/lib/gateway/client-context.test.ts` (unit)

#### Scenario: Session client context: missing headers (boundary)
- **WHEN** the inbound request has no `User-Agent` and no `X-Forwarded-For`
- **THEN** the refresh and revoke calls SHALL still be made, with neither header set, and succeed as today
- **VERIFIED BY**: `team-frontend/src/lib/gateway/refresh.test.ts` (unit)

#### Scenario: Session client context: refresh failure behaviour unchanged (error)
- **WHEN** `RefreshSession` fails with Unauthenticated, or times out after 3 s, with client context attached
- **THEN** the system SHALL behave exactly as `frontend-session-continuity` S9 and S10 (clear both cookies; render anonymous and keep cookies)
- **VERIFIED BY**: `team-frontend/src/middleware.test.ts` (unit)

### Requirement: Every gateway call carries the browser's client IP

`team-frontend`, `team-frontend-seller` and `team-frontend-admin` SHALL send `X-Forwarded-For` on every gateway call made while serving a browser request (server components, server actions, route handlers and middleware), derived by `clientContextFrom(headers)` of the inbound request: the entry `TRUSTED_PROXY_HOPS` from the right, never the leftmost, omitted when invalid or when the chain is shorter than the hop count. The IP SHALL be attached by the shared gateway interceptor, so no call-site can forget it, and an explicit client context passed by a caller SHALL take precedence over the ambient one. A gateway call made outside a browser request (build time, background work) SHALL send no `X-Forwarded-For`, and the gateway then uses the frontend's own address. The browser `User-Agent` SHALL still be forwarded only by the calls that create, refresh or revoke a session. The three apps SHALL hold identical copies of `auth.ts`, `client-context.ts` and their tests under `src/lib/gateway/`.

#### Scenario: Client IP on a public read: an anonymous listing read forwards the browser IP
- **WHEN** an anonymous browser at `203.0.113.9` (one trusted hop) loads a page whose server component calls `search` through `makeClients()` with no explicit client context
- **THEN** the gateway request carries `X-Forwarded-For: 203.0.113.9`, no `User-Agent` of the browser and no `Authorization` header
- **VERIFIED BY**: `team-frontend/src/lib/gateway/auth.test.ts` `forwards the ambient client IP on every call`
- **VERIFIED BY**: `team-frontend-seller/src/lib/gateway/auth.test.ts` `forwards the ambient client IP on every call`
- **VERIFIED BY**: `team-frontend-admin/src/lib/gateway/auth.test.ts` `forwards the ambient client IP on every call`

#### Scenario: Client IP on a public read: a spoofed leftmost entry is ignored (permission)
- **WHEN** the inbound request carries `X-Forwarded-For: 6.6.6.6, 198.51.100.4` with `TRUSTED_PROXY_HOPS=1` and a server component makes any gateway call
- **THEN** the gateway request carries `X-Forwarded-For: 198.51.100.4`
- **VERIFIED BY**: `team-frontend/src/lib/gateway/client-context.test.ts` `ambient client IP ignores the leftmost entry`

#### Scenario: Client IP on a public read: an explicit client context wins
- **WHEN** a caller passes `client: { ip: "203.0.113.9", userAgent: "AgoraTest/2" }` and the ambient request IP is `198.51.100.4`
- **THEN** the gateway request carries `X-Forwarded-For: 203.0.113.9` and `User-Agent: AgoraTest/2`
- **VERIFIED BY**: `team-frontend/src/lib/gateway/auth.test.ts` `explicit client context takes precedence`

#### Scenario: Client IP on a public read: no request scope (boundary)
- **WHEN** a gateway call is made where no inbound request exists (the sitemap build) or the inbound request has no valid client IP
- **THEN** the call is made with no `X-Forwarded-For` and succeeds as today
- **VERIFIED BY**: `team-frontend/src/lib/gateway/auth.test.ts` `sends no forwarded-for outside a request`

#### Scenario: Client IP on a public read: an invalid or too-short chain is not forwarded (error)
- **WHEN** the inbound `X-Forwarded-For` is `not-an-ip`, or holds one entry while `TRUSTED_PROXY_HOPS=2`
- **THEN** the gateway call is made without `X-Forwarded-For` and is not rejected by the frontend
- **VERIFIED BY**: `team-frontend/src/lib/gateway/client-context.test.ts` `ambient client IP omits invalid or short chains`
