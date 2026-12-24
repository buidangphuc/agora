## MODIFIED Requirements

### Requirement: GTM page_location hides admin queries

The GTM destination SHALL push `page_location` with all query parameters and the fragment removed when the path is `/admin` or begins with `/admin/`; for every other path it SHALL remove `returnUrl` and the fragment and keep the other parameters.

#### Scenario: Referrer hygiene: admin page_location is path only
- **WHEN** consent is granted and the browser is at `https://shop.example/admin/audit?target_id=u-1&actor_id=u-2#x`
- **THEN** the pushed `page_location` equals `https://shop.example/admin/audit`
- **VERIFIED BY**: `apps/buyer/src/lib/analytics/destinations/gtm.test.ts` `admin page_location drops all query and fragment`

#### Scenario: Referrer hygiene: look-alike path is not treated as admin
- **WHEN** the browser is at `/administrator?q=1` and at `/adminx?q=1`
- **THEN** the pushed `page_location` keeps `?q=1` in both cases
- **VERIFIED BY**: `gtm.test.ts` `admin match is segment exact`

#### Scenario: Referrer hygiene: the admin root is stripped too
- **WHEN** the browser is at `/admin?x=1`, at `/ADMIN/users?x=1` and at `/admin/users/?x=1`
- **THEN** the pushed `page_location` has no query in each case
- **VERIFIED BY**: `gtm.test.ts` `admin root and case variants stripped`

#### Scenario: Referrer hygiene: non-admin pages keep other params
- **WHEN** the browser is at `/listing/abc?variant=v2&returnUrl=%2Fx`
- **THEN** the pushed `page_location` is `/listing/abc?variant=v2`
- **VERIFIED BY**: `gtm.test.ts` `keeps other params` (existing, must stay green)

#### Scenario: Referrer hygiene: login page_location still has no returnUrl
- **WHEN** the login page is viewed at `/login?returnUrl=%2Faccount%2Forders%2Fo-9`
- **THEN** the pushed `page_location` equals origin plus `/login` with no `returnUrl` and no `o-9`
- **VERIFIED BY**: `gtm.test.ts` `strips returnUrl from page_location` (existing, FEATURES id `auth.login-return.page-location-has-no-returnurl`)

#### Scenario: Referrer hygiene: non-admin signed-in user on an admin URL gets the stripped location too
- **WHEN** a signed-in buyer with consent is at `/admin/users?query=x` (403 view shown)
- **THEN** the pushed `page_location` equals the origin plus `/admin/users`
- **VERIFIED BY**: `gtm.test.ts` `admin page_location drops all query and fragment` (path rule is independent of the principal)

#### Scenario: Referrer hygiene: no push without analytics consent
- **WHEN** the latest consent update does not grant `analytics_storage` and a navigation occurs
- **THEN** no `page_location` and no `page_referrer` entry is pushed
- **VERIFIED BY**: `gtm.test.ts` `[Referrer hygiene: no push without analytics consent] no page_location and no page_referrer without consent`

#### Scenario: Referrer hygiene: page_location never holds a fragment
- **WHEN** `/verify-email#token=abc` and `/search?q=1#top` are viewed with analytics consent
- **THEN** the pushed `page_location` does not contain `#`, the token or `top`, and the second keeps `?q=1`
- **VERIFIED BY**: `apps/buyer/src/lib/analytics/destinations/gtm.test.ts` `page_location drops the fragment on every path`
