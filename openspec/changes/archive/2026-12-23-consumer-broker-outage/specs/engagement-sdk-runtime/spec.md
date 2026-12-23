## MODIFIED Requirements

### Requirement: The listing.events consumer runs on the SDK consumer with a retry budget

The service SHALL consume `KAFKA_LISTING_TOPIC` with group `KAFKA_CONSUMER_GROUP`, a fresh group starting at the earliest offset, through `consume.NewConsumer` with DLQ topic `<topic>.dlq`, handing each record to the `ListingEventHandler` of the requirement above. The consumer SHALL retry a failing record by a budget of 25 s per record (`RetryBudget`, no `MaxAttempts`) and SHALL poll one record at a time (`MaxPollRecords` 1), so one poll takes at most the budget plus one handler call and stays under the 60 s group rebalance timeout. A record whose bytes cannot be decoded SHALL go to the DLQ after one attempt; any other handler failure SHALL be retried, with at least 2 attempts, until the budget is spent and then go to the DLQ, after which the offset advances. When a record cannot be handled and its DLQ produce fails with an error that is not a transient broker error, the consumer SHALL return an error, the offset SHALL NOT advance and the process SHALL exit non-zero.

#### Scenario: Engagement SDK: Undecodable record is dead-lettered after one attempt
- **WHEN** a record with bytes that are not an `EventEnvelope` is consumed
- **THEN** it is produced to `listing.events.dlq` with its original key and value after exactly 1 handler attempt and the offset advances (a record that decodes but fails the handler, for example one with an empty listing id, takes the retry-budget path of the next scenario)
- **VERIFIED BY**: team-engagement `internal/events` `TestUndecodableRecordGoesStraightToDLQ`

#### Scenario: Engagement SDK: Failing record is parked within the retry budget
- **WHEN** the store fails every call for a valid record and the consumer runs with a retry budget of at most 500 ms
- **THEN** the handler is called at least 2 times for that record, the record is produced to `listing.events.dlq` once the budget is spent, and the offset advances
- **VERIFIED BY**: team-engagement `internal/events` `TestFailingRecordParkedWithinTheRetryBudget`

#### Scenario: Engagement SDK: Unparkable record stops the service
- **WHEN** the handler keeps failing until the retry budget is spent and the DLQ produce also fails with an error that is not a transient broker error
- **THEN** the consumer returns an error, the offset does not advance, and `app.Run` returns that error
- **VERIFIED BY**: team-engagement `internal/app` `TestConsumerFailureStopsService`

#### Scenario: Engagement SDK: A new group backfills from the start
- **WHEN** the topic holds 3 published-listing events and a service with a new consumer group starts
- **THEN** `seller_listings` holds the 3 rows
- **VERIFIED BY**: team-engagement `internal/events` `TestNewGroupBackfillsFromEarliest`
