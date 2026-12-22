## MODIFIED Requirements

### Requirement: Every gateway call carries the browser's client IP

`team-frontend`, `team-frontend-seller` and `team-frontend-admin` SHALL send `X-Forwarded-For` on every gateway call made while serving a browser request (server components, server actions, route handlers and middleware), derived by `clientContextFrom(headers)` of the inbound request: the entry `TRUSTED_PROXY_HOPS` from the right, never the leftmost, omitted when invalid or when the chain is shorter than the hop count. The IP SHALL be attached by the shared gateway interceptor, so no call-site can forget it, and an explicit client context passed by a caller SHALL take precedence over the ambient one. A gateway call made outside a browser request (build time, background work) SHALL send no `X-Forwarded-For`, and the gateway then uses the frontend's own address. The browser `User-Agent` SHALL still be forwarded only by the calls that create, refresh or revoke a session. The interceptor and the client context reader SHALL exist once, in `@fe-platform/gateway-server`, and no app SHALL hold a copy.

#### Scenario: Client IP on a public read: an anonymous listing read forwards the browser IP
- **WHEN** an anonymous browser at `203.0.113.9` (one trusted hop) loads a page whose server component calls `search` through `makeClients()` with no explicit client context
- **THEN** the gateway request carries `X-Forwarded-For: 203.0.113.9`, no `User-Agent` of the browser and no `Authorization` header
- **VERIFIED BY**: `fe-platform/packages/gateway-server/src/auth.test.ts` `forwards the ambient client IP on every call`

#### Scenario: Client IP on a public read: a spoofed leftmost entry is ignored (permission)
- **WHEN** the inbound request carries `X-Forwarded-For: 6.6.6.6, 198.51.100.4` with `TRUSTED_PROXY_HOPS=1` and a server component makes any gateway call
- **THEN** the gateway request carries `X-Forwarded-For: 198.51.100.4`
- **VERIFIED BY**: `fe-platform/packages/gateway-server/src/client-context.test.ts` `ambient client IP ignores the leftmost entry`

#### Scenario: Client IP on a public read: an explicit client context wins
- **WHEN** a caller passes `client: { ip: "203.0.113.9", userAgent: "AgoraTest/2" }` and the ambient request IP is `198.51.100.4`
- **THEN** the gateway request carries `X-Forwarded-For: 203.0.113.9` and `User-Agent: AgoraTest/2`
- **VERIFIED BY**: `fe-platform/packages/gateway-server/src/auth.test.ts` `explicit client context takes precedence`

#### Scenario: Client IP on a public read: no request scope (boundary)
- **WHEN** a gateway call is made where no inbound request exists (the sitemap build) or the inbound request has no valid client IP
- **THEN** the call is made with no `X-Forwarded-For` and succeeds as today
- **VERIFIED BY**: `fe-platform/packages/gateway-server/src/auth.test.ts` `sends no forwarded-for outside a request`

#### Scenario: Client IP on a public read: an invalid or too-short chain is not forwarded (error)
- **WHEN** the inbound `X-Forwarded-For` is `not-an-ip`, or holds one entry while `TRUSTED_PROXY_HOPS=2`
- **THEN** the gateway call is made without `X-Forwarded-For` and is not rejected by the frontend
- **VERIFIED BY**: `fe-platform/packages/gateway-server/src/client-context.test.ts` `ambient client IP omits invalid or short chains`
