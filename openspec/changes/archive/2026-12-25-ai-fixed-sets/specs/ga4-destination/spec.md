## ADDED Requirements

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
