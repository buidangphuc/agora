## ADDED Requirements

### Requirement: The GA4 relay identity map loses the erased user

WHEN the GA4 relay is enabled, the `ga4-relay` process SHALL consume `identity.events` (`IDENTITY_EVENTS_TOPIC`) in its own consumer group `GA4_RELAY_ERASURE_CONSUMER_GROUP` (default `team-analytics.ga4-relay-erasure`) and, for an envelope of type `platform.identity.v1.UserErased`, SHALL delete the row of that user in `ga4_relay_client_map` (the relay's own DuckDB file, which the warehouse writer's erasure consumer cannot reach). Offsets SHALL be committed only after the delete committed. An undecodable envelope or a `UserErased` with an empty `user_id` SHALL be published to `GA4_RELAY_ERASURE_DLQ_TOPIC` (default `identity.events.analytics-relay.dlq`) and then committed past; any other envelope type SHALL be skipped without a DLQ record. The delete SHALL be idempotent, and no log record SHALL carry the raw user id. After the delete, an `OrderPaidEvent` of that buyer SHALL find no mapping and send nothing. The relay SHALL refuse to start when `GA4_RELAY_ERASURE_CONSUMER_GROUP` or `GA4_RELAY_ERASURE_DLQ_TOPIC` is empty while the relay is enabled, and `.env.example` SHALL list both keys.

#### Scenario: AUE-41 UserErased deletes the relay mapping
- **WHEN** buyer U has a client-id mapping and a `UserErased` for U is consumed by the relay, then an `OrderPaidEvent` for U arrives
- **THEN** the row of U in `ga4_relay_client_map` is gone, the GA4 mock receives 0 requests, and the rows of other buyers are unchanged
- **VERIFIED BY**: team-analytics `internal/events` `TestRelayErasureDeletesClientMapRow`
- **VERIFIED BY**: team-analytics `internal/app` `TestRelayErasedBuyerPurchaseSendsNothing`

#### Scenario: AUE-42 A replayed UserErased changes nothing
- **WHEN** the same `UserErased` for U is consumed twice by the relay
- **THEN** both complete without error, no DLQ record is written and the table equals its state after the first
- **VERIFIED BY**: team-analytics `internal/events` `TestRelayErasureReplayIsNoOp`

#### Scenario: AUE-43 Poison records go to the relay erasure DLQ
- **WHEN** a record that is not a valid `EventEnvelope`, and a `UserErased` with an empty `user_id`, are produced to `identity.events`
- **THEN** each is published to `identity.events.analytics-relay.dlq` with an `error` header, no table changes, and the offset advances past both
- **VERIFIED BY**: team-analytics `internal/events` `TestRelayErasureParksMalformed`

#### Scenario: AUE-44 A failed delete is retried and commits nothing
- **WHEN** the DuckDB delete for U fails
- **THEN** the offset is not committed, the row of U is unchanged, and the redelivery deletes it once the database accepts writes
- **VERIFIED BY**: team-analytics `internal/events` `TestRelayErasureFailureRetriesWithoutCommit`

#### Scenario: AUE-45 Another event type is skipped
- **WHEN** a `UserStatusChanged` envelope is produced to `identity.events`
- **THEN** no row changes, no DLQ record is written and the offset advances
- **VERIFIED BY**: team-analytics `internal/events` `TestRelayErasureSkipsOtherTypes`

#### Scenario: AUE-46 The erased id is not logged
- **WHEN** a `UserErased` for U is consumed and one delete fails
- **THEN** the captured log output does not contain U's id
- **VERIFIED BY**: team-analytics `internal/events` `TestRelayErasureLogsNoRawUserID`

#### Scenario: AUE-47 An empty relay erasure setting refuses start
- **WHEN** the relay loads settings with the GA4 relay enabled and `GA4_RELAY_ERASURE_CONSUMER_GROUP` empty, then with `GA4_RELAY_ERASURE_DLQ_TOPIC` empty
- **THEN** each load fails with an error naming the empty key, and with the relay disabled neither is required
- **VERIFIED BY**: team-analytics `internal/config` `TestLoadRejectsEmptyRelayErasureSettings`
- **VERIFIED BY**: team-analytics `internal/config` `TestEnvExampleListsRelayErasureKeys`
