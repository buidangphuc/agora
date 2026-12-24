## MODIFIED Requirements

### Requirement: Properties of the new types are preserved

The consumer SHALL persist the `properties` map, `listing_id`, session and anonymous ids and the envelope attribution of a new-type event exactly as received, and SHALL apply the existing consent rules to it.

#### Scenario: Loop storage: properties and listing id are preserved
- **WHEN** an `ai_interaction` event with properties `surface=assistant`, `action=accepted` and listing id "l-1", and an `alert_subscribe` event with `alert_type=price_drop`, are mapped
- **THEN** each record carries exactly those properties and listing id, and the principal id of the envelope
- **VERIFIED BY**: `analytics` `internal/events` `TestNewLoopEventsPreservePropertiesAndPrincipal`
- **VERIFIED BY**: `e2e/tests/e2e/features/tracking/loop_event_storage.feature` `Loop storage: a produced event of each new type reaches the warehouse`

#### Scenario: Loop storage: an event with no properties is stored with empty properties
- **WHEN** a `referral_redeem` event with no properties is consumed
- **THEN** its row exists with the `properties` column holding the JSON text `{}` (not NULL), as the DuckDB writer stores an empty map, and no error is raised
- **VERIFIED BY**: `analytics` `internal/events` `TestReferralRedeemWithoutPropertiesIsStored`

#### Scenario: Loop storage: the client id is blanked without analytics consent
- **WHEN** a `sign_up` event carries a ga_client_id and a consent snapshot with analytics false
- **THEN** the stored `ga_client_id` is empty
- **VERIFIED BY**: `analytics` `internal/events` `TestNewLoopEventClientIdBlankedWithoutConsent`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/tracking_test.go` `TestClientIdIsBlankedWithoutAnalyticsConsent`

#### Scenario: Loop storage: a replayed event is stored once
- **WHEN** the same `login` envelope (same event id) is produced to analytics.events twice
- **THEN** the warehouse holds exactly one row for that event id after a 10 second settle (same pattern as `features/tracking/ingest_idempotency.feature`)
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/duckdb_test.go` `TestWriteIsIdempotentOnEventID`
