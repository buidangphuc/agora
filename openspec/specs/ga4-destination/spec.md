# ga4-destination Specification

## Purpose
Sends consented web analytics to one GA4 property per environment, with a pseudonymous user id and a matching Content-Security-Policy.

## Requirements

### Requirement: Versioned GTM container with GA4 tags

The repository SHALL contain `apps/buyer/analytics/gtm-container.json`, a GTM container export
defining one GA4 configuration tag and GA4 event tags triggered by dataLayer ecommerce events. Every
tag SHALL require `analytics_storage=granted` (consent settings) and no tag SHALL send `purchase`.

#### Scenario: Container defines event tags for the ecommerce funnel

- **WHEN** the container JSON is parsed
- **THEN** it has exactly 1 GA4 configuration tag and one GA4 event tag per event in
  {view_item_list, select_item, view_item, add_to_cart, remove_from_cart, view_cart, begin_checkout,
  add_shipping_info, add_payment_info}, each with a custom-event trigger of the same name
- **VERIFIED BY**: `apps/buyer/src/lib/analytics/gtm-container.test.ts` `[Container defines event tags for the ecommerce funnel] %s has exactly one GA4 event tag with a same-name CUSTOM_EVENT trigger`

#### Scenario: Every tag is consent-gated

- **WHEN** the container JSON is parsed
- **THEN** every tag requires `analytics_storage` consent and 0 tags are unconditional
- **VERIFIED BY**: `apps/buyer/src/lib/analytics/gtm-container.test.ts` `[Every tag is consent-gated] every tag requires analytics_storage and none is unconditional`

#### Scenario: Purchase is not sent from the browser

- **WHEN** the container JSON is parsed
- **THEN** it contains 0 tags whose event name is `purchase` (server-side Measurement Protocol is the only purchase source)
- **VERIFIED BY**: `apps/buyer/src/lib/analytics/gtm-container.test.ts` `[Purchase is not sent from the browser] no tag has event name purchase`

#### Scenario: Container contains no key or secret values

- **WHEN** the container JSON is scanned
- **THEN** it contains 0 occurrences of any value of `GA4_USER_ID_HMAC_KEY` or `GA4_API_SECRET`, and the measurement id is a variable, not a literal
- **VERIFIED BY**: `apps/buyer/src/lib/analytics/gtm-container.test.ts` `[Container contains no key or secret values] no secret literals`

### Requirement: Pseudonymous GA4 user_id

The frontend server SHALL compute the GA4 `user_id` as lowercase hex HMAC-SHA256 of the session
principal id keyed by `GA4_USER_ID_HMAC_KEY`, and `GET /api/analytics/identity` SHALL return it only
to an authenticated caller whose `agora_consent` cookie has `a=1`. The client SHALL push it to the
dataLayer as `{ user_id }` only after the analytics `consent update`. The frontend server SHALL take the
principal id only from the gateway edge endpoint `GET /api/session/principal`, which verifies the bearer
(JWKS signature, expiry, revocation) and returns 200 `{"principalId": "<sub>"}` with `Cache-Control: no-store`,
or 401 with an empty body for a missing, invalid, expired or revoked token; a 401 or any gateway error makes
the identity endpoint answer 204 (Clarifications R1 Q1).

#### Scenario: Logged-in buyer with analytics consent gets a stable HMAC

- **WHEN** an authenticated buyer with `agora_consent` `a=1` calls `GET /api/analytics/identity` twice
- **THEN** both responses are 200 with the same 64-char hex `userId` equal to HMAC-SHA256(user id, key), and the body contains no raw user id, email or name
- **VERIFIED BY**: `apps/buyer/src/app/api/analytics/identity/route.test.ts` `[Logged-in buyer with analytics consent gets a stable HMAC] 200 twice with same hex`; `apps/buyer/src/lib/analytics/ga4/userId.test.ts` `equals the reference lowercase-hex HMAC-SHA256 of the id with the explicit key`; `apps/buyer/src/app/api/analytics/identity/route.test.ts` `[Logged-in buyer ...] body has no raw user id, email or name`; `edge/gateway/internal/edge/session_principal_test.go` `TestSessionPrincipal_OnlyVerifiedTokens`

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
- **THEN** no further `user_id` push occurs in that page session and the next identity call returns 204
- **VERIFIED BY**: `apps/buyer/src/features/tracking/AnalyticsProvider.test.tsx` `[Consent withdrawal stops user_id] after a push, withdrawal (a=0 event) then re-apply adds no further user_id`, `apps/buyer/src/app/api/analytics/identity/route.test.ts` `same session: a=1 -> 200, then a=0 -> 204`

### Requirement: CSP allows Google hosts only when GA4 is configured

The frontend SHALL emit a `Content-Security-Policy` header whose `script-src`, `connect-src` and
`img-src` include `https://www.googletagmanager.com`, `https://*.google-analytics.com`, `https://*.analytics.google.com` and `https://region1.google-analytics.com` (deviation from 00-spec's two hosts: these are real GA4 endpoints) if and only
if `NEXT_PUBLIC_GTM_ID` is non-empty, and SHALL include no other third-party analytics host.

#### Scenario: Configured environment allowlists the Google hosts

- **WHEN** a page is served with `NEXT_PUBLIC_GTM_ID=GTM-XXXX`
- **THEN** the CSP header contains `googletagmanager.com` in `script-src` and `*.google-analytics.com`, `*.analytics.google.com` and `region1.google-analytics.com` in `connect-src`, and a GTM load in the browser produces 0 CSP violation reports
- **VERIFIED BY**: `apps/buyer/src/next-config.test.ts` `Configured environment allowlists the Google hosts`

#### Scenario: Unconfigured environment has no Google host

- **WHEN** a page is served with `NEXT_PUBLIC_GTM_ID` empty (dev/CI/e2e)
- **THEN** the CSP header contains 0 occurrences of `googletagmanager.com`, `google-analytics.com` or `analytics.google.com` and the browser makes 0 requests to either host
- **VERIFIED BY**: `apps/buyer/src/next-config.test.ts` `Unconfigured environment has no Google host`

#### Scenario: Unlisted host is blocked

- **WHEN** a script from a host outside the allowlist is injected
- **THEN** the browser blocks it and reports a CSP violation
- **VERIFIED BY**: `apps/buyer/src/next-config.test.ts` `Unlisted host is blocked: no wildcard source and no arbitrary third party`; `apps/buyer/next.config.test.ts` `headers() sets Referrer-Policy and keeps CSP`

### Requirement: One GA4 property per environment, debug in staging

The frontend SHALL take the GTM id from `NEXT_PUBLIC_GTM_ID` per environment (one GA4 property per
environment) and SHALL set `debug_mode=true` on GA4 events only when `NEXT_PUBLIC_APP_ENV=staging`.

#### Scenario: Staging events carry debug_mode

- **WHEN** a GA4 event is pushed with `NEXT_PUBLIC_APP_ENV=staging` and analytics consent granted
- **THEN** the dataLayer config entry has `debug_mode: true`
- **VERIFIED BY**: `apps/buyer/src/lib/analytics/destinations/gtm.test.ts` `[Staging events carry debug_mode] staging`

#### Scenario: Production events do not carry debug_mode

- **WHEN** the same push happens with `NEXT_PUBLIC_APP_ENV=production`
- **THEN** the dataLayer has no `debug_mode` key set to true
- **VERIFIED BY**: `apps/buyer/src/lib/analytics/destinations/gtm.test.ts` `[Production events do not carry debug_mode] NEXT_PUBLIC_APP_ENV=%j pushes no debug_mode`

#### Scenario: No IDs in dev, CI and e2e

- **WHEN** the app starts with `NEXT_PUBLIC_GTM_ID` and `GA4_USER_ID_HMAC_KEY` unset
- **THEN** no GTM script element exists, `/api/analytics/identity` returns 204, and 0 requests go to Google
- **VERIFIED BY**: `apps/buyer/src/app/api/analytics/identity/route.test.ts` `[Missing key disables the feature] unset key -> 204 for a consented, logged-in caller`

### Requirement: ga_client_id in first-party beacons

First-party `/api/track` beacons SHALL include `gaClientId` parsed from the `_ga` cookie only while
analytics consent is granted; otherwise `gaClientId` SHALL be omitted or empty.

#### Scenario: Beacon carries the client id with analytics consent

- **WHEN** `_ga=GA1.1.1234567890.1700000000` is set, analytics consent is granted and a view event is queued
- **THEN** the flushed beacon has `gaClientId` equal to `1234567890.1700000000` (client-id part, no `GA1.1.` prefix)
- **VERIFIED BY**: `packages/web/analytics/src/queue.test.ts` `Beacon carries the client id with analytics consent: JSON key gaClientId`

#### Scenario: No consent means no client id

- **WHEN** `_ga` is set but analytics consent is denied or the `agora_consent` cookie is absent
- **THEN** every flushed beacon has an empty `gaClientId` and the `_ga` cookie is not read
- **VERIFIED BY**: `packages/web/analytics/src/queue.test.ts` `No consent means no client id: body never contains the id`, `packages/web/analytics/src/dispatcher.test.ts` `No consent means no client id: analytics denied`

#### Scenario: Malformed or missing _ga cookie

- **WHEN** `_ga` is absent or does not match `GA1.<n>.<a>.<b>`
- **THEN** `gaClientId` is empty and no exception reaches the caller
- **VERIFIED BY**: `packages/web/analytics/src/dispatcher.test.ts` `Malformed or missing _ga cookie: %s -> empty, no throw`

#### Scenario: Batched events share the consent decision

- **WHEN** consent flips from denied to granted between two queued events of one batch
- **THEN** each beacon uses the consent state at its own enqueue time, so the earlier event keeps an empty `gaClientId`
- **VERIFIED BY**: `packages/web/analytics/src/queue.test.ts` `Batched events share the consent decision: pre-consent beacon empty, later one carries id (one batch)`

#### Scenario: gaClientId is bounded to 64 characters

- **WHEN** the parsed client-id part exceeds 64 characters
- **THEN** `gaClientId` is empty
- **VERIFIED BY**: `packages/web/analytics/src/dispatcher.test.ts` `gaClientId is bounded to 64 characters: exactly 64 kept, 65 dropped`

### Requirement: A withdrawal clears the pushed user_id

WHEN analytics consent is withdrawn after a `user_id` was pushed, the client SHALL push `{ event: "ga4_identity", user_id: null }` to the dataLayer once, after the `consent update` with `analytics_storage=denied`, so that no later tag can read the old value. The entry carries no id, so it is not one of the `user_id` pushes that the requirement "Pseudonymous GA4 user_id" stops on withdrawal. WHEN no id was pushed, THE SYSTEM SHALL push nothing. WHEN consent is granted again, the id SHALL be fetched and pushed again.

#### Scenario: A withdrawal after a push clears the id once
- **WHEN** consent is withdrawn after `user_id` was pushed, and an unrelated consent change follows
- **THEN** exactly one more `ga4_identity` entry follows the denied `consent update`, with `user_id` null, and no id is pushed
- **VERIFIED BY**: `apps/buyer/src/features/tracking/AnalyticsProvider.test.tsx` `[Consent withdrawal stops user_id] after a push, withdrawal (a=0 event) then re-apply adds no further user_id`

#### Scenario: Consent granted again pushes the id again
- **WHEN** consent is withdrawn after `user_id` was pushed and is then granted again
- **THEN** the `ga4_identity` entries carry the id, null and the id, in this order
- **VERIFIED BY**: `apps/buyer/src/features/tracking/AnalyticsProvider.test.tsx` `[Consent withdrawal stops user_id] consent granted again after a withdrawal pushes the id again`

#### Scenario: A withdrawal without a pushed id clears nothing
- **WHEN** consent is withdrawn before any `user_id` was pushed
- **THEN** the dataLayer receives no `ga4_identity` entry
- **VERIFIED BY**: `apps/buyer/src/features/tracking/AnalyticsProvider.test.tsx` `[Consent withdrawal stops user_id] withdrawal while the identity fetch is in flight: late response is not pushed`

### Requirement: The warehouse view and the browser use the same GA4 names

The view `ga4_events` and the GA4 reconciliation of `analytics` SHALL give each event type the name that the web package sends to GA4.

#### Scenario: A favourite is add_to_wishlist in ga4_events

- **WHEN** one event of each stored type is read from `ga4_events`
- **THEN** each name equals `contracts/testdata/ga4-event-names.json`, with `add_to_wishlist` and not `favorite` for a favourite
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/ga4_names_test.go` `TestGA4EventsViewUsesTheSharedEventNames`, `packages/web/analytics/src/ga4-names.contract.test.ts` `%s is the GA4 event %s`, `contexts/analytics/analytics/internal/events/ga4_names_contract_test.go` `TestTheSharedGA4NamesCoverEveryEventType`

#### Scenario: An event type without another GA4 name keeps its own

- **WHEN** an event of type `share` is read from `ga4_events`
- **THEN** its name is `share`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/ga4_names_test.go` `TestGA4EventsViewUsesTheSharedEventNames`
