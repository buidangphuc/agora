## MODIFIED Requirements

### Requirement: The tracking and order consumer commits only after a durable write and dead-letters a poison batch within the retry budget

The tracking and order consumer SHALL be a `consume.BatchConsumer` on `KAFKA_ANALYTICS_TOPIC` and `KAFKA_ORDER_TOPIC` in group `KAFKA_CONSUMER_GROUP`, SHALL fetch at most `BATCH_MAX_SIZE` records and wait at most `BATCH_FLUSH_INTERVAL_SECONDS` per fetch, SHALL write the tracking rows and order-fact rows of a fetch and return success only when both writes succeed so the SDK commits, SHALL return a write error unchanged so the SDK retries the same batch for a retry budget of 25 s counted from its first failure (`RetryBudget` 25 s, no `MaxAttempts`) and then dead-letters it to `KAFKA_DLQ_TOPIC` and commits, SHALL skip an envelope that is neither a tracking event nor an order event, and SHALL send an undecodable record to `KAFKA_DLQ_TOPIC` after the other records of its batch are written, without dead-lettering those. The dead-letter copy SHALL go through the redacting producer and carry the SDK `dlq-*` headers, and no header or log line SHALL contain the record key. Decode failures SHALL be counted once per handled batch, after its writes succeeded. When the dead-letter write fails, no offset of the batch SHALL be committed, and handling the batch again SHALL add no duplicate row.

#### Scenario: A poison batch is dead-lettered within the retry budget and the group moves on
- **WHEN** a batch of 2 tracking records is produced to `analytics.events` on a Redpanda broker and the warehouse writer fails every write
- **THEN** both records appear on `analytics.events.dlq` within 30 s with the same keys, the writer was called at least 2 times within a 500 ms retry budget and the group offset is past them
- **VERIFIED BY**: `analytics` `internal/app` `TestPoisonBatchIsDeadLetteredWithinTheRetryBudget`

#### Scenario: A decoded batch is written and acknowledged
- **WHEN** the batch handler receives 3 tracking records and 2 order-fact records and the writer succeeds
- **THEN** the writer holds 3 tracking rows and the order-fact rows of the 2 records and the handler returns nil
- **VERIFIED BY**: `analytics` `internal/events` `TestBatchHandlerWritesTrackingAndOrderFactsThenAcknowledges`

#### Scenario: A write failure is returned for retry, not skipped
- **WHEN** the batch handler receives 2 tracking records and the writer returns an error
- **THEN** the handler returns that error and it does not wrap `events.ErrDeadLetter`
- **VERIFIED BY**: `analytics` `internal/events` `TestWriteFailureIsReturnedForRetry`

#### Scenario: A non-tracking envelope is skipped without a row
- **WHEN** the batch handler receives an envelope whose type is neither `platform.analytics.v1.TrackingEvent` nor an order event type
- **THEN** the writer holds 0 rows and the handler returns nil
- **VERIFIED BY**: `analytics` `internal/events` `TestNonTrackingEnvelopeIsSkipped`

#### Scenario: An undecodable tracking payload is counted and the rest of the batch is written
- **WHEN** a batch holds one record of type `platform.analytics.v1.TrackingEvent` with a corrupt payload and 2 valid tracking records
- **THEN** the writer holds 2 rows, the decode-failure counter increases by 1 and the handler names only the corrupt record for the dead-letter topic
- **VERIFIED BY**: `analytics` `internal/events` `TestUndecodableRecordIsCountedAndTheRestIsWritten`

#### Scenario: A failing decode counter does not block the batch
- **WHEN** a batch holds one corrupt tracking record and 2 valid tracking records and `RecordDecodeFailures` returns an error
- **THEN** the error is logged, the writer holds 2 rows and the handler names only the corrupt record for the dead-letter topic
- **VERIFIED BY**: `analytics` `internal/events` `TestDecodeCounterFailureDoesNotFailTheBatch`

#### Scenario: A record with an empty key does not fail the batch
- **WHEN** the batch handler receives a corrupt record whose key is empty
- **THEN** the handler names that record for the dead-letter topic and the log line carries the `key_fp` of the empty key
- **VERIFIED BY**: `analytics` `internal/events` `TestEmptyKeyRecordIsHandled`

#### Scenario: A maximum-size batch is handled well inside the rebalance timeout
- **WHEN** a batch of `BATCH_MAX_SIZE` (500) tracking records is written to a DuckDB file in a temporary directory
- **THEN** one write completes in under 5 s and the options carry `MaxPollRecords` 500 and a `RetryBudget` of 25 s, so one poll takes at most the first write (5 s), the 25 s budget counted from the first failure and the last write (5 s), 35 s in all, under the 60 s group rebalance timeout
- **VERIFIED BY**: `analytics` `internal/events` `TestMaxSizeBatchWriteFitsRebalanceBudget`

#### Scenario: The batch bounds come from the settings
- **WHEN** the consumer options are built from `BATCH_MAX_SIZE=500` and `BATCH_FLUSH_INTERVAL_SECONDS=2`
- **THEN** `MaxPollRecords` is 500, `RetryBudget` is 25 s with no `MaxAttempts`, the fetch max wait is 2 s and the dead-letter topic is `analytics.events.dlq`
- **VERIFIED BY**: `analytics` `internal/events` `TestMainConsumerOptionsFromSettings`

#### Scenario: One bad record among 100 does not cost the other 99
- **WHEN** a batch of 99 valid tracking records and 1 undecodable record is handled twice on a DuckDB warehouse
- **THEN** the table holds 99 rows and each run names only the undecodable record for the dead-letter topic
- **VERIFIED BY**: `analytics` `internal/events` `TestOneBadRecordAmong100IsNamedAndTheRestIsWrittenOnce`

#### Scenario: A failed write counts no decode failure
- **WHEN** a batch holds an undecodable record and the warehouse write of the others fails
- **THEN** the handler returns the write error for retry, names no record for the dead-letter topic and does not change the decode-failure counter
- **VERIFIED BY**: `analytics` `internal/events` `TestWriteFailureComesBeforeDecodeFailures`

#### Scenario: Undecodable records of both topics land on their dead-letter topics
- **WHEN** a record that is not an `EventEnvelope` and then a valid record are produced to `analytics.events` and to `listing.events` on a Redpanda broker
- **THEN** each bad record appears on `analytics.events.dlq` or `listing.events.analytics.dlq` with its key, value and `dlq-*` headers within 30 s, no `dlq-*` header contains the key, and both valid records are stored
- **VERIFIED BY**: `analytics` `internal/app` `TestUndecodableRecordsAreDeadLetteredAndLaterOnesStored`

### Requirement: The listing and engagement consumers use the SDK and skip types they do not need

The listing consumer SHALL be a `consume.BatchConsumer` on `KAFKA_LISTING_TOPIC` in group `KAFKA_LISTING_CONSUMER_GROUP` starting at the earliest offset with dead-letter topic `KAFKA_LISTING_DLQ_TOPIC` and a `RetryBudget` of 25 s without `MaxAttempts`, and SHALL send an undecodable record to that topic, through the redacting producer, after the other records of its batch are upserted, without dead-lettering those. The one-off `listing-replay` job SHALL log and skip an undecodable record, because the live consumer has sent it to the dead-letter topic. The engagement consumer SHALL be a `consume.Consumer` on `ENGAGEMENT_EVENTS_TOPIC` in group `ENGAGEMENT_CONSUMER_GROUP` whose handler SHALL return `consume.Permanent` for an undecodable envelope or payload, so the SDK writes it to `ENGAGEMENT_DLQ_TOPIC` and commits, SHALL acknowledge a well-formed envelope whose type has no engagement fact without writing a row or a dead-letter record, and SHALL write every other decodable record to `engagement_facts`, with `MaxPollRecords` set to 1 and a `RetryBudget` of 25 s without `MaxAttempts`, so that `MaxPollRecords x (RetryBudget + 2 x one write of at most 5 s)` is 35 s, under the 60 s group rebalance timeout. The identity-events erasure consumer (`ERASURE_CONSUMER_GROUP`) SHALL use the same `MaxPollRecords` and `RetryBudget`.

#### Scenario: The listing consumer starts at the earliest offset in its own group
- **WHEN** the listing consumer spec is built from the default settings
- **THEN** it has group `analytics.listing-attrs`, topic `listing.events`, start-at-earliest true and dead-letter topic `listing.events.analytics.dlq`
- **VERIFIED BY**: `analytics` `internal/events` `TestListingConsumerSpecFromSettings`

#### Scenario: A poison listing batch is dead-lettered and the group moves on
- **WHEN** a batch of 2 `ListingChanged` records is produced to `listing.events` on a Redpanda broker and the listing writer fails every upsert
- **THEN** both records appear on `listing.events.analytics.dlq` within 30 s with the same keys, the writer was called at least 2 times within a 500 ms retry budget and the group offset is past them
- **VERIFIED BY**: `analytics` `internal/app` `TestPoisonListingBatchIsDeadLettered`

#### Scenario: An undecodable listing record is skipped and the batch is upserted
- **WHEN** a listing batch holds 1 corrupt record and 2 valid `ListingChanged` records
- **THEN** the writer upserts 2 listing rows and the handler names only the corrupt record for the dead-letter topic
- **VERIFIED BY**: `analytics` `internal/events` `TestListingBatchSkipsUndecodableRecord`

#### Scenario: Engagement polls fit the rebalance timeout
- **WHEN** the engagement consumer options are built from the default settings
- **THEN** `MaxPollRecords` is 1 and `RetryBudget` is 25 s with no `MaxAttempts`, `1 x (25 s + 2 x 5 s)` is 35 s, under 60 s, and the erasure consumer options carry the same values
- **VERIFIED BY**: `analytics` `internal/events` `TestEngagementOptionsFitRebalanceBudget`

#### Scenario: A malformed engagement record is permanent
- **WHEN** the engagement handler receives a record whose value is not an `EventEnvelope`
- **THEN** it returns an error that wraps `events.ErrDeadLetter` (returned through `consume.Permanent`) and writes no row
- **VERIFIED BY**: `analytics` `internal/events` `TestMalformedEngagementRecordIsPermanent`

#### Scenario: An engagement type without a fact is skipped
- **WHEN** the engagement handler receives a well-formed envelope of type `ListingRatingChanged`, `DisputeResolved` or one it does not know
- **THEN** it returns nil, writes no row and logs no dead-letter warning
- **VERIFIED BY**: `analytics` `internal/events` `TestUnneededEngagementTypeIsSkipped`

#### Scenario: A valid engagement record reaches engagement_facts
- **WHEN** the engagement handler receives a `FavoriteAdded` envelope
- **THEN** the writer holds one `favorite_added` fact for that user and listing
- **VERIFIED BY**: `analytics` `internal/events` `TestValidEngagementRecordIsWritten`

#### Scenario: A failing engagement write is returned for retry
- **WHEN** the engagement handler receives a valid record and the writer returns an error
- **THEN** the handler returns that error and it does not wrap `events.ErrDeadLetter`
- **VERIFIED BY**: `analytics` `internal/events` `TestEngagementWriteFailureIsTransient`

#### Scenario: A malformed engagement record lands on the dead-letter topic and the group moves on
- **WHEN** a record that is not an `EventEnvelope` and then a valid `FavoriteAdded` record are produced to `engagement.events` on a Redpanda broker and the engagement consumer runs
- **THEN** a record with the same key and the headers `dlq-source-topic` and `dlq-error` appears on `engagement.events.analytics.dlq` within 30 s and the favourite reaches `engagement_facts`
- **VERIFIED BY**: `analytics` `internal/app` `TestMalformedEngagementRecordIsDeadLetteredAndGroupMovesOn`
