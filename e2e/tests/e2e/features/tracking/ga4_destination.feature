@tracking @analytics
Feature: GA4 destination - GTM container, pseudonymous user_id, CSP, debug mode and ga_client_id
  The repository ships a consent-gated GTM container with GA4 tags, the frontend serves a
  pseudonymous HMAC user_id only to consenting authenticated callers, the CSP allows Google hosts
  only when a GTM id is configured, debug_mode is staging-only, and first-party beacons carry the
  GA4 client id only under analytics consent. Google hosts are mocked in e2e.

  Scenario: Unlisted host is blocked
    When a visitor opens the home page while recording CSP violations
    And a script from an unlisted host is injected
    Then the browser blocks it and reports a CSP violation
