## REMOVED Requirements

### Requirement: The listing and engagement consumers use the SDK and keep their groups and start offsets

**Reason**: An engagement type without a fact is healthy traffic for another consumer, so it is no longer dead-lettered.

**Migration**: Replaced by "The listing and engagement consumers use the SDK and skip types they do not need" in this capability. Groups, topics, offsets and budgets are unchanged.

## ADDED Requirements

### Requirement: The listing and engagement consumers use the SDK and skip types they do not need

The listing consumer SHALL be a `consume.BatchConsumer` on `KAFKA_LISTING_TOPIC` in group `KAFKA_LISTING_CONSUMER_GROUP` starting at the earliest offset with dead-letter topic `KAFKA_LISTING_DLQ_TOPIC` and a `RetryBudget` of 25 s without `MaxAttempts`, and SHALL skip and log an undecodable record without dead-lettering its batch. The engagement consumer SHALL be a `consume.Consumer` on `ENGAGEMENT_EVENTS_TOPIC` in group `ENGAGEMENT_CONSUMER_GROUP` whose handler SHALL return `consume.Permanent` for an undecodable envelope or payload, so the SDK writes it to `ENGAGEMENT_DLQ_TOPIC` and commits, SHALL acknowledge a well-formed envelope whose type has no engagement fact without writing a row or a dead-letter record, and SHALL write every other decodable record to `engagement_facts`, with `MaxPollRecords` set to 1 and a `RetryBudget` of 25 s without `MaxAttempts`, so that `MaxPollRecords x (RetryBudget + 2 x one write of at most 5 s)` is 35 s, under the 60 s group rebalance timeout. The identity-events erasure consumer (`ERASURE_CONSUMER_GROUP`) SHALL use the same `MaxPollRecords` and `RetryBudget`.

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
- **THEN** the writer upserts 2 listing rows and the handler returns nil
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
