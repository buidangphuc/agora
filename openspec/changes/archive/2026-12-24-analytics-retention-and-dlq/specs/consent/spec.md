## MODIFIED Requirements

### Requirement: Consent cookie format
The frontend SHALL persist the buyer's choice in the first-party cookie `agora_consent` with the value `v=1&a=<0|1>&m=<0|1>&p=<0|1>&ts=<unix seconds>` (`&` separators, no `;`), attributes `Path=/; SameSite=Lax; Max-Age=15552000` plus `Secure` on https and no `HttpOnly`, SHALL treat the flags as independent, SHALL cap the value at 256 bytes, and SHALL treat an absent, malformed (including missing or non-numeric `ts`, a repeated key, or a part without `=`) or unknown-version cookie as all groups denied with version 0. The frontend and the gateway SHALL read the same cookie value as the same choice.

#### Scenario: Accept all writes the cookie
- **WHEN** a buyer clicks "Accept all" on the banner at unix time T
- **THEN** `document.cookie` contains `agora_consent=v=1&a=1&m=1&p=1&ts=T` within 100 ms and the banner is removed from the DOM
- **VERIFIED BY**: `packages/web/analytics/src/consent.test.ts` "Accept all writes the cookie: value v=1&a=1&m=1&p=1&ts=T"
- **VERIFIED BY**: `apps/buyer/src/features/consent/ConsentBanner.test.tsx` "Accept all writes v=1&a=1&m=1&p=1 and removes the banner"

#### Scenario: Reject all writes the cookie
- **WHEN** a buyer clicks "Reject all"
- **THEN** the cookie value is `v=1&a=0&m=0&p=0&ts=<unix>` and 0 requests go to `googletagmanager.com` or `google-analytics.com`
- **VERIFIED BY**: `packages/web/analytics/src/consent.test.ts` "Reject all writes the cookie: value v=1&a=0&m=0&p=0&ts=T"
- **VERIFIED BY**: `apps/buyer/src/features/consent/ConsentBanner.test.tsx` "Reject all writes v=1&a=0&m=0&p=0 and removes the banner"
- **VERIFIED BY**: `apps/buyer/src/features/consent/ConsentBanner.test.tsx` "injects no googletagmanager/google-analytics script and no request"

#### Scenario: Granular choice is stored per group
- **WHEN** a buyer enables only personalization and clicks "Save choices"
- **THEN** the cookie value is `v=1&a=0&m=0&p=1&ts=<unix>`
- **VERIFIED BY**: `packages/web/analytics/src/consent.test.ts` "Granular choice is stored per group: only personalization"
- **VERIFIED BY**: `apps/buyer/src/features/consent/ConsentBanner.test.tsx` "Save choices with only personalization writes a=0&m=0&p=1"

#### Scenario: Unknown version is treated as denied
- **WHEN** `agora_consent` holds `v=2&a=1&m=1&p=1&ts=1760000000`
- **THEN** the consent module returns all three groups false with version 0 and the banner is shown
- **VERIFIED BY**: `packages/web/analytics/src/consent.test.ts` "Unknown version is treated as denied"
- **VERIFIED BY**: `apps/buyer/src/features/consent/ConsentBanner.test.tsx` "an invalid cookie (unknown version) still shows the banner"

#### Scenario: Missing fields are treated as denied
- **WHEN** `agora_consent` holds `a=1&m=1`
- **THEN** the consent module returns all three groups false with version 0 and the banner is shown
- **VERIFIED BY**: `packages/web/analytics/src/consent.test.ts` "Missing fields are treated as denied"

#### Scenario: Non-0/1 flag is treated as denied
- **WHEN** `agora_consent` holds `v=1&a=2&m=0&p=0&ts=1760000000`
- **THEN** the consent module returns all three groups false with version 0 and the banner is shown
- **VERIFIED BY**: `packages/web/analytics/src/consent.test.ts` "Non-0/1 flag is treated as denied"

#### Scenario: Non-numeric or missing ts is treated as denied
- **WHEN** `agora_consent` holds `v=1&a=1&m=1&p=1&ts=abc` or `v=1&a=1&m=1&p=1`
- **THEN** the consent module returns all three groups false with version 0 and the banner is shown
- **VERIFIED BY**: `packages/web/analytics/src/consent.test.ts` "Non-numeric or missing ts is treated as denied"

#### Scenario: Flags are independent
- **WHEN** `agora_consent` holds `v=1&a=0&m=0&p=1&ts=1760000000`
- **THEN** the consent module returns personalization true, analytics false and marketing false with version 1
- **VERIFIED BY**: `packages/web/analytics/src/consent.test.ts` "Flags are independent: p=1 only -> personalization true, version 1"

#### Scenario: Oversized cookie is treated as denied
- **WHEN** `agora_consent` holds a valid-looking value longer than 256 bytes
- **THEN** the consent module returns all three groups false with version 0
- **VERIFIED BY**: `packages/web/analytics/src/consent.test.ts` "Oversized cookie is treated as denied"

#### Scenario: Boundary at the 180-day lifetime
- **WHEN** the cookie is written
- **THEN** its Max-Age equals 15552000 seconds (180 days) and the cookie has `SameSite=Lax`, no `HttpOnly`, `Secure` on https, and a browser without the cookie sees the banner again
- **VERIFIED BY**: `packages/web/analytics/src/consent.test.ts` "Boundary at the 180-day lifetime: Path, Max-Age, SameSite=Lax, no HttpOnly, no Secure on http"
- **VERIFIED BY**: `packages/web/analytics/src/consent.test.ts` "Boundary at the 180-day lifetime: Secure on https"

#### Scenario: A repeated key or a part without a value is treated as denied
- **WHEN** `agora_consent` holds `v=1&a=0&m=0&p=0&ts=1760000000&a=1` or `v=1&a=1&m=1&p=1&ts=1760000000&x`
- **THEN** the consent module returns all three groups false with version 0
- **VERIFIED BY**: `packages/web/analytics/src/consent.test.ts` "A repeated key or a part without a value is treated as denied"

#### Scenario: The frontend and the gateway read a cookie the same way
- **WHEN** every value of the shared table `packages/web/analytics/testdata/consent-cookies.json` is read by the frontend parser and by the gateway parser
- **THEN** both give the groups and the version of the table
- **VERIFIED BY**: `packages/web/analytics/src/consent.test.ts` "The frontend and the gateway read a cookie the same way"
- **VERIFIED BY**: `edge/gateway/internal/edge/consent_cookie_test.go` "TestConsentCookie_SharedTable"
