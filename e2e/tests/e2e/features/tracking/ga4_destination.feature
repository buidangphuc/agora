@tracking @analytics
Feature: GA4 destination - GTM container, pseudonymous user_id, CSP, debug mode and ga_client_id
  The repository ships a consent-gated GTM container with GA4 tags, the frontend serves a
  pseudonymous HMAC user_id only to consenting authenticated callers, the CSP allows Google hosts
  only when a GTM id is configured, debug_mode is staging-only, and first-party beacons carry the
  GA4 client id only under analytics consent. Google hosts are mocked in e2e.
  Scenarios that need a special build/stack are marked in their steps: the HMAC reference needs
  E2E_GA4_USER_ID_HMAC_KEY (the frontend must run with the same GA4_USER_ID_HMAC_KEY); the
  staging/production debug scenarios need E2E_APP_ENV matching the frontend NEXT_PUBLIC_APP_ENV;
  the unconfigured-GTM scenarios apply only to a frontend built without NEXT_PUBLIC_GTM_ID.

  # ── Versioned GTM container ──────────────────────────────────────────

  Scenario: Logged-in buyer with analytics consent gets a stable HMAC
    Given the GA4 identity endpoint is deployed
    And a buyer is logged in
    When the buyer calls the identity endpoint twice with analytics consent
    Then both identity responses are 200 with the same 64-char hex userId equal to the reference HMAC
    And the identity body contains no raw user id, email or name

  Scenario: Unlisted host is blocked
    When a visitor opens the home page while recording CSP violations
    And a script from an unlisted host is injected
    Then the browser blocks it and reports a CSP violation

  # ── One property per environment, debug in staging ───────────────────
