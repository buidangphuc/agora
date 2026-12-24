## ADDED Requirements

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
