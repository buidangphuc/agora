## MODIFIED Requirements

### Requirement: Pseudonymous GA4 user_id

The frontend server SHALL compute the GA4 `user_id` as lowercase hex HMAC-SHA256 of the session
principal id keyed by `GA4_USER_ID_HMAC_KEY`, and `GET /api/analytics/identity` SHALL return it only
to an authenticated caller whose `agora_consent` cookie has `a=1`. The client SHALL push it to the
dataLayer as `{ user_id }` only after the analytics `consent update`. WHEN analytics consent is withdrawn after a `user_id` was pushed, the client SHALL push `{ event: "ga4_identity", user_id: null }` once, after the denied `consent update`, so that no later tag can read the old value. The frontend server SHALL take the
principal id only from the gateway edge endpoint `GET /api/session/principal`, which verifies the bearer
(JWKS signature, expiry, revocation) and returns 200 `{"principalId": "<sub>"}` with `Cache-Control: no-store`,
or 401 with an empty body for a missing, invalid, expired or revoked token; a 401 or any gateway error makes
the identity endpoint answer 204 (Clarifications R1 Q1).

#### Scenario: Logged-in buyer with analytics consent gets a stable HMAC

- **WHEN** an authenticated buyer with `agora_consent` `a=1` calls `GET /api/analytics/identity` twice
- **THEN** both responses are 200 with the same 64-char hex `userId` equal to HMAC-SHA256(user id, key), and the body contains no raw user id, email or name

#### Scenario: No analytics consent yields no user_id

- **WHEN** an authenticated buyer with `a=0` or no `agora_consent` cookie calls the endpoint
- **THEN** the response is 204 with an empty body and the dataLayer receives 0 `user_id` pushes
- **VERIFIED BY**: `apps/buyer/src/app/api/analytics/identity/route.test.ts` `[No analytics consent yields no user_id] a=0 -> 204 empty body`, `apps/buyer/src/features/tracking/AnalyticsProvider.test.tsx` `no cookie: no identity fetch and 0 user_id pushes`

#### Scenario: Anonymous caller yields no user_id

- **WHEN** a caller with `a=1` but no valid session calls the endpoint
- **THEN** the response is 204 and no HMAC is computed
- **VERIFIED BY**: `apps/buyer/src/app/api/analytics/identity/route.test.ts` `[Anonymous caller yields no user_id] a=1 without session -> 204`

#### Scenario: Forged session cookie yields no user_id

- **WHEN** a caller with `a=1` presents a `session` cookie holding a well-formed JWT with a future `exp`, a `sub` naming another user and an invalid signature, and calls `GET /api/analytics/identity`
- **THEN** the response is 204 with an empty body
- **VERIFIED BY**: `apps/buyer/src/app/api/analytics/identity/route.test.ts` `[Forged session cookie yields no user_id] forged sub is never HMACed when gateway rejects`, `edge/gateway/internal/edge/session_principal_test.go` `TestSessionPrincipal_OnlyVerifiedTokens`

#### Scenario: Gateway principal endpoint accepts only verified tokens

- **WHEN** `GET /api/session/principal` is called with no bearer, a bad signature, an expired token or a revoked token, and then with a valid token
- **THEN** the first four answer 401 with an empty body, and the valid token answers 200 `{"principalId"}` equal to its `sub` with `Cache-Control: no-store`
- **VERIFIED BY**: `edge/gateway/internal/edge/session_principal_test.go` "TestSessionPrincipal_OnlyVerifiedTokens" (Clarifications R1 Q1)

#### Scenario: Missing key disables the feature

- **WHEN** `GA4_USER_ID_HMAC_KEY` is unset or empty
- **THEN** the endpoint returns 204 for every caller and no error is logged containing the key or user id
- **VERIFIED BY**: `apps/buyer/src/app/api/analytics/identity/route.test.ts` `[Missing key disables the feature] empty key -> 204 and nothing logged with key or user id`

#### Scenario: Caller cannot request another user's id

- **WHEN** the request carries a `userId` query parameter or body naming another user
- **THEN** the parameter is ignored and the returned value, if any, is the HMAC of the session principal only
- **VERIFIED BY**: `apps/buyer/src/app/api/analytics/identity/route.test.ts` `[Caller cannot request another user's id] userId query param is ignored`

#### Scenario: Response is not cacheable

- **WHEN** the endpoint answers 200 or 204
- **THEN** the response has `Cache-Control: no-store`
- **VERIFIED BY**: `apps/buyer/src/app/api/analytics/identity/route.test.ts` `[Response is not cacheable] 204 has Cache-Control no-store`

#### Scenario: Identity calls are fast

- **WHEN** 100 identity calls run against the endpoint
- **THEN** p95 latency < 50 ms

#### Scenario: Consent withdrawal stops user_id

- **WHEN** consent is withdrawn after `user_id` was pushed, i.e. the dataLayer receives a `consent update` with `analytics_storage=denied`, or the `agora_consent` cookie becomes `a=0`
- **THEN** exactly one more `ga4_identity` entry follows the denied `consent update`, with `user_id` null, no user id is pushed after it while consent stays withdrawn, and the next identity call returns 204
- **VERIFIED BY**: `apps/buyer/src/features/tracking/AnalyticsProvider.test.tsx` `[Consent withdrawal stops user_id] after a push, withdrawal (a=0 event) clears the id once and re-apply adds nothing`, `apps/buyer/src/app/api/analytics/identity/route.test.ts` `same session: a=1 -> 200, then a=0 -> 204`

#### Scenario: A withdrawal without a pushed id clears nothing
- **WHEN** consent is withdrawn before any `user_id` was pushed
- **THEN** the dataLayer receives no `ga4_identity` entry
- **VERIFIED BY**: `apps/buyer/src/features/tracking/AnalyticsProvider.test.tsx` `[A withdrawal without a pushed id clears nothing] withdrawal while the identity fetch is in flight: late response is not pushed`
