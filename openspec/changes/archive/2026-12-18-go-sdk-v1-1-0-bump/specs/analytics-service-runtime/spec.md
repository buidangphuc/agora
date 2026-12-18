## MODIFIED Requirements

### Requirement: The listing and engagement consumers use the SDK and keep their groups and start offsets

The listing consumer SHALL be a `consume.BatchConsumer` on `KAFKA_LISTING_TOPIC` in group `KAFKA_LISTING_CONSUMER_GROUP` starting at the earliest offset with dead-letter topic `KAFKA_LISTING_DLQ_TOPIC` and a `RetryBudget` of 25 s without `MaxAttempts`, and SHALL skip and log an undecodable record without dead-lettering its batch. The engagement consumer SHALL be a `consume.Consumer` on `ENGAGEMENT_EVENTS_TOPIC` in group `ENGAGEMENT_CONSUMER_GROUP` whose handler SHALL return `consume.Permanent` for an undecodable envelope or an unknown engagement type, so the SDK writes it to `ENGAGEMENT_DLQ_TOPIC` and commits, and SHALL write every decodable record to `engagement_facts`, with `MaxPollRecords` set to 1 and a `RetryBudget` of 25 s without `MaxAttempts`, so that `MaxPollRecords x (RetryBudget + 2 x one write of at most 5 s)` is 35 s, under the 60 s group rebalance timeout. The identity-events erasure consumer (`ERASURE_CONSUMER_GROUP`) SHALL use the same `MaxPollRecords` and `RetryBudget`.

#### Scenario: The listing consumer starts at the earliest offset in its own group
- **WHEN** the listing consumer spec is built from the default settings
- **THEN** it has group `team-analytics-listing-attrs`, topic `listing.events`, start-at-earliest true and dead-letter topic `listing.events.analytics.dlq`
- **VERIFIED BY**: team-analytics `internal/events` `TestListingConsumerSpecFromSettings`

#### Scenario: A poison listing batch is dead-lettered and the group moves on
- **WHEN** a batch of 2 `ListingChanged` records is produced to `listing.events` on a Redpanda broker and the listing writer fails every upsert
- **THEN** both records appear on `listing.events.analytics.dlq` within 30 s with the same keys, the writer was called at least 2 times within a 500 ms retry budget and the group offset is past them
- **VERIFIED BY**: team-analytics `internal/app` `TestPoisonListingBatchIsDeadLettered`

#### Scenario: An undecodable listing record is skipped and the batch is upserted
- **WHEN** a listing batch holds 1 corrupt record and 2 valid `ListingChanged` records
- **THEN** the writer upserts 2 listing rows and the handler returns nil
- **VERIFIED BY**: team-analytics `internal/events` `TestListingBatchSkipsUndecodableRecord`

#### Scenario: Engagement polls fit the rebalance timeout
- **WHEN** the engagement consumer options are built from the default settings
- **THEN** `MaxPollRecords` is 1 and `RetryBudget` is 25 s with no `MaxAttempts`, `1 x (25 s + 2 x 5 s)` is 35 s, under 60 s, and the erasure consumer options carry the same values
- **VERIFIED BY**: team-analytics `internal/events` `TestEngagementOptionsFitRebalanceBudget`

#### Scenario: A malformed engagement record is permanent
- **WHEN** the engagement handler receives a record whose value is not an `EventEnvelope`
- **THEN** it returns an error that wraps `events.ErrDeadLetter` (returned through `consume.Permanent`) and writes no row
- **VERIFIED BY**: team-analytics `internal/events` `TestMalformedEngagementRecordIsPermanent`

#### Scenario: An unknown engagement type is permanent
- **WHEN** the engagement handler receives a well-formed envelope of an unknown type
- **THEN** it returns an error that wraps both `ErrUnknownEngagementType` and `events.ErrDeadLetter`
- **VERIFIED BY**: team-analytics `internal/events` `TestUnknownEngagementTypeIsPermanent`

#### Scenario: A valid engagement record reaches engagement_facts
- **WHEN** the engagement handler receives a `FavoriteAdded` envelope
- **THEN** the writer holds one `favorite_added` fact for that user and listing
- **VERIFIED BY**: team-analytics `internal/events` `TestValidEngagementRecordIsWritten`

#### Scenario: A failing engagement write is returned for retry
- **WHEN** the engagement handler receives a valid record and the writer returns an error
- **THEN** the handler returns that error and it does not wrap `events.ErrDeadLetter`
- **VERIFIED BY**: team-analytics `internal/events` `TestEngagementWriteFailureIsTransient`

#### Scenario: A malformed engagement record lands on the dead-letter topic and the group moves on
- **WHEN** a record that is not an `EventEnvelope` and then a valid `FavoriteAdded` record are produced to `engagement.events` on a Redpanda broker and the engagement consumer runs
- **THEN** a record with the same key and the headers `dlq-source-topic` and `dlq-error` appears on `engagement.events.analytics.dlq` within 30 s and the favourite reaches `engagement_facts`
- **VERIFIED BY**: team-analytics `internal/app` `TestMalformedEngagementRecordIsDeadLetteredAndGroupMovesOn`

### Requirement: The GA4 relay is a gRPC-health-only consumer that dead-letters through the SDK

The relay SHALL consume `analytics.events` and `order.events` through `consume.Consumer` in group `GA4_RELAY_CONSUMER_GROUP` when `GA4_API_SECRET` and `GA4_MEASUREMENT_ID` are both set. `Relay.Handle` SHALL return nil for a processed, ignored or already-sent record, SHALL return `consume.Permanent` after incrementing `ga4_relay_failed_total{reason}` for an undecodable envelope, an `OrderPaidEvent` without order id, a 4xx send error or exhausted retries, and SHALL return a non-permanent error for a ledger or mapping-store failure so the SDK retries it for a retry budget of 25 s counted from its first failure (`RetryBudget` 25 s, no `MaxAttempts`), after which the SDK dead-letters the record to `GA4_RELAY_DLQ_TOPIC` and commits, counting each failed attempt in `ga4_relay_failed_total{reason="store"}`, and SHALL set `MaxPollRecords` to 1 so a GA4 outage (up to 40 s on one record, which ends in `consume.Permanent` and is not retried by the consumer) and a ledger or mapping-store lookup outage (the first call of at most 5 s, the 25 s budget and the last call of at most 5 s, 35 s) each stay inside the 60 s group rebalance timeout. The 5 delivery attempts inside `Relay.Handle` are unchanged.

#### Scenario: A processed order returns nil
- **WHEN** `Relay.Handle` receives an `OrderPaidEvent` for `o1` with a mapped buyer and the GA4 stub answers 204
- **THEN** it returns nil and the ledger contains `o1`
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestHandleSentOrderReturnsNil`

#### Scenario: A permanent 4xx is dead-lettered by the SDK
- **WHEN** `Relay.Handle` receives an `OrderPaidEvent` for `o2` and the GA4 stub answers 400
- **THEN** it returns an error that wraps `ga4relay.ErrDeadLetter` (returned through `consume.Permanent`), `ga4_relay_failed_total{reason="4xx"}` increases by 1 and the ledger does not contain `o2`
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestHandle4xxIsPermanent`

#### Scenario: Exhausted retries are permanent
- **WHEN** `Relay.Handle` receives an `OrderPaidEvent` and the GA4 stub answers 503 for all 5 attempts
- **THEN** it returns an error that wraps `ga4relay.ErrDeadLetter` and `ga4_relay_failed_total{reason="exhausted"}` increases by 1
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestHandleExhaustedRetriesIsPermanent`

#### Scenario: An invalid envelope is permanent
- **WHEN** `Relay.Handle` receives a value that is not an `EventEnvelope`
- **THEN** it returns an error that wraps `ga4relay.ErrDeadLetter` and `ga4_relay_failed_total{reason="invalid"}` increases by 1
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestHandleInvalidEnvelopeIsPermanent`

#### Scenario: A ledger failure is transient
- **WHEN** `Relay.Handle` receives an `OrderPaidEvent` and the ledger lookup returns an error
- **THEN** it returns that error, it does not wrap `ga4relay.ErrDeadLetter` and the GA4 stub receives 0 requests
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestHandleLedgerFailureIsTransient`

#### Scenario: A mapping store failure is transient
- **WHEN** the analytics-events handler receives a consented tracking event and the mapping store returns an error
- **THEN** it returns that error and it does not wrap `ga4relay.ErrDeadLetter`
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestMappingStoreFailureIsTransient`

#### Scenario: A rejected paid order lands on the relay dead-letter topic
- **WHEN** an `OrderPaidEvent` is produced to `order.events` on a Redpanda broker, the relay runs against a GA4 stub answering 400 and a second valid order follows
- **THEN** the first record appears on `analytics.ga4-relay.dlq` within 30 s with header `dlq-source-topic=order.events` and the second order is sent once
- **VERIFIED BY**: team-analytics `internal/app` `TestRejectedOrderIsDeadLetteredAndNextOrderSent`

#### Scenario: A redelivered order is sent once
- **WHEN** `Relay.Handle` receives the same `OrderPaidEvent` for `o1` 3 times
- **THEN** the GA4 stub receives exactly 1 request
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestHandleRedeliveryIsIdempotent`

#### Scenario: The relay polls one record at a time
- **WHEN** the relay consumer options are built from the default settings
- **THEN** `MaxPollRecords` is 1, `RetryBudget` is 25 s with no `MaxAttempts`, one record handled at the worst case of 40 s fits the 60 s group rebalance timeout and a store outage on one record takes at most 35 s, under 60 s
- **VERIFIED BY**: team-analytics `internal/ga4relay` `TestRelayConsumerOptionsFitRebalanceBudget`

#### Scenario: The relay health reflects the relay DuckDB file only when enabled
- **WHEN** the relay is enabled and its DuckDB ping fails
- **THEN** the overall health status becomes NOT_SERVING within one health interval plus 1 s (the test injects a 200 ms interval and asserts within 1.2 s) and `liveness` stays SERVING
- **VERIFIED BY**: team-analytics `internal/app` `TestRelayReadinessFollowsDuckDBWhenEnabled`

#### Scenario: A Kafka outage does not flip relay readiness
- **WHEN** the relay is enabled with `KAFKA_BROKERS` pointing at a closed port and its DuckDB ping succeeds
- **THEN** the overall health status stays SERVING for 10 s and the registered check names are exactly `duckdb`
- **VERIFIED BY**: team-analytics `internal/app` `TestRelayReadinessIgnoresKafka`


## REMOVED Requirements

### Requirement: The tracking and order consumer commits only after a durable write and dead-letters a poison batch

**Reason**: The requirement and its scenario "A poison batch is dead-lettered after 5 attempts and the group moves on" state an attempt count (5) and a backoff sum (about 1.5 s). go-sdk `v1.1.0` retries by a time budget, so the batch consumers now retry for 25 s from the first failure.

**Migration**: Replaced by "The tracking and order consumer commits only after a durable write and dead-letters a poison batch within the retry budget" in this change, which states the 25 s budget and restates the rebalance bound as the budget plus a first and a last write.


## ADDED Requirements

### Requirement: The tracking and order consumer commits only after a durable write and dead-letters a poison batch within the retry budget

The tracking and order consumer SHALL be a `consume.BatchConsumer` on `KAFKA_ANALYTICS_TOPIC` and `KAFKA_ORDER_TOPIC` in group `KAFKA_CONSUMER_GROUP`, SHALL fetch at most `BATCH_MAX_SIZE` records and wait at most `BATCH_FLUSH_INTERVAL_SECONDS` per fetch, SHALL write the tracking rows and order-fact rows of a fetch and return success only when both writes succeed so the SDK commits, SHALL return a write error unchanged so the SDK retries the same batch for a retry budget of 25 s counted from its first failure (`RetryBudget` 25 s, no `MaxAttempts`) and then dead-letters it to `KAFKA_DLQ_TOPIC` and commits, SHALL skip an envelope that is neither a tracking event nor an order event, and SHALL count and skip an undecodable record without dead-lettering the other records of its batch.

#### Scenario: A poison batch is dead-lettered within the retry budget and the group moves on
- **WHEN** a batch of 2 tracking records is produced to `analytics.events` on a Redpanda broker and the warehouse writer fails every write
- **THEN** both records appear on `analytics.events.dlq` within 30 s with the same keys, the writer was called at least 2 times within a 500 ms retry budget and the group offset is past them
- **VERIFIED BY**: team-analytics `internal/app` `TestPoisonBatchIsDeadLetteredWithinTheRetryBudget`

#### Scenario: A decoded batch is written and acknowledged
- **WHEN** the batch handler receives 3 tracking records and 2 order-fact records and the writer succeeds
- **THEN** the writer holds 3 tracking rows and the order-fact rows of the 2 records and the handler returns nil
- **VERIFIED BY**: team-analytics `internal/events` `TestBatchHandlerWritesTrackingAndOrderFactsThenAcknowledges`

#### Scenario: A write failure is returned for retry, not skipped
- **WHEN** the batch handler receives 2 tracking records and the writer returns an error
- **THEN** the handler returns that error and it does not wrap `events.ErrDeadLetter`
- **VERIFIED BY**: team-analytics `internal/events` `TestWriteFailureIsReturnedForRetry`

#### Scenario: A non-tracking envelope is skipped without a row
- **WHEN** the batch handler receives an envelope whose type is neither `platform.analytics.v1.TrackingEvent` nor an order event type
- **THEN** the writer holds 0 rows and the handler returns nil
- **VERIFIED BY**: team-analytics `internal/events` `TestNonTrackingEnvelopeIsSkipped`

#### Scenario: An undecodable tracking payload is counted and the rest of the batch is written
- **WHEN** a batch holds one record of type `platform.analytics.v1.TrackingEvent` with a corrupt payload and 2 valid tracking records
- **THEN** the writer holds 2 rows, the decode-failure counter increases by 1 and the handler returns nil
- **VERIFIED BY**: team-analytics `internal/events` `TestUndecodableRecordIsCountedAndTheRestIsWritten`

#### Scenario: A failing decode counter does not block the batch
- **WHEN** a batch holds one corrupt tracking record and 2 valid tracking records and `RecordDecodeFailures` returns an error
- **THEN** the error is logged with `key_fp`, the writer holds 2 rows and the handler returns nil
- **VERIFIED BY**: team-analytics `internal/events` `TestDecodeCounterFailureDoesNotFailTheBatch`

#### Scenario: A record with an empty key does not fail the batch
- **WHEN** the batch handler receives a corrupt record whose key is empty
- **THEN** the handler returns nil and the log line carries the `key_fp` of the empty key
- **VERIFIED BY**: team-analytics `internal/events` `TestEmptyKeyRecordIsHandled`

#### Scenario: A maximum-size batch is handled well inside the rebalance timeout
- **WHEN** a batch of `BATCH_MAX_SIZE` (500) tracking records is written to a DuckDB file in a temporary directory
- **THEN** one write completes in under 5 s and the options carry `MaxPollRecords` 500 and a `RetryBudget` of 25 s, so one poll takes at most the first write (5 s), the 25 s budget counted from the first failure and the last write (5 s), 35 s in all, under the 60 s group rebalance timeout
- **VERIFIED BY**: team-analytics `internal/events` `TestMaxSizeBatchWriteFitsRebalanceBudget`

#### Scenario: The batch bounds come from the settings
- **WHEN** the consumer options are built from `BATCH_MAX_SIZE=500` and `BATCH_FLUSH_INTERVAL_SECONDS=2`
- **THEN** `MaxPollRecords` is 500, `RetryBudget` is 25 s with no `MaxAttempts`, the fetch max wait is 2 s and the dead-letter topic is `analytics.events.dlq`
- **VERIFIED BY**: team-analytics `internal/events` `TestMainConsumerOptionsFromSettings`
