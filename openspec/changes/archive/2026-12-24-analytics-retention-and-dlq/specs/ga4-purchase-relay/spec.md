## MODIFIED Requirements

### Requirement: Client id mapping
The relay SHALL keep, per `buyer_id`, the `ga_client_id` of the most recent `analytics.events` TrackingEvent whose `ga_client_id` is non-empty and whose `consent.analytics` is true, and SHALL NOT record events with empty `ga_client_id`, denied analytics consent or empty `buyer_id`. WHEN an event for a buyer has `consent.analytics=false`, THE SYSTEM SHALL delete that buyer's mapping. WHEN the buyer was erased (capability `analytics-warehouse-erasure`), THE SYSTEM SHALL NOT record a mapping, whatever the consent of the event. Mappings expire after a TTL of 30 days and are stored in a relay-owned table via the `analytics` warehouse adapter.

#### Scenario: Latest consented client id wins
- **WHEN** buyer `b1` emits events with `ga_client_id` `111.1` then `222.2`, both with `consent.analytics=true`
- **THEN** the mapping for `b1` is `222.2`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/ga4relay/mapping_test.go` `TestMappingLatestConsentedClientIDWins`, `contexts/analytics/analytics/internal/ga4relay/store_test.go` `TestMappingStoreContract_DuckDB`

#### Scenario: Denied consent deletes the mapping
- **WHEN** `b1` has a mapping `222.2` and then an event for `b1` arrives with `consent.analytics=false`
- **THEN** the mapping for `b1` no longer exists, the event is counted in `ga4_relay_mapping_skipped_total{reason="no_consent"}` and a later `OrderPaidEvent` for `b1` sends 0 requests
- **VERIFIED BY**: `contexts/analytics/analytics/internal/ga4relay/mapping_test.go` `TestMappingDeniedConsentDeletesMapping`, `contexts/analytics/analytics/internal/ga4relay/store_test.go` `TestMappingStoreContract_DuckDB`

#### Scenario: Anonymous event is ignored
- **WHEN** an event has an empty `buyer_id` or an anonymous principal (the gateway sends the id `anonymous`)
- **THEN** no mapping is written
- **VERIFIED BY**: `contexts/analytics/analytics/internal/ga4relay/mapping_test.go` `TestMappingAnonymousEventIsIgnored`

#### Scenario: Mapping expires
- **WHEN** 30 days pass with no new consented event for `b1`
- **THEN** a later `OrderPaidEvent` for `b1` finds no mapping and sends nothing
- **VERIFIED BY**: `contexts/analytics/analytics/internal/ga4relay/mapping_test.go` "TestMappingExpiresAfter30Days" (Clarifications R1 Q1)

#### Scenario: A late consented event of an erased buyer writes no mapping
- **WHEN** `b1` is erased and then a `TrackingEvent` of `b1` with `ga_client_id` `222.2` and `consent.analytics=true` is consumed
- **THEN** the event is acknowledged and `b1` has no mapping
- **VERIFIED BY**: `contexts/analytics/analytics/internal/ga4relay/tombstone_test.go` `TestLateConsentedEventOfErasedBuyerWritesNoMapping`
