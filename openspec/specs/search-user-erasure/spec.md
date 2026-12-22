# search-user-erasure Specification

## Purpose
Defines how team-search deletes an erased user's saved searches.

## Requirements

### Requirement: An erased user's saved searches are deleted

On `identity.events/UserErased` team-search SHALL delete every `saved_searches` row of the user and no row of another user. The consumer SHALL run in the indexer binary with its own consumer group (`KAFKA_ERASURE_CONSUMER_GROUP`, default `team-search-erasure`) on `IDENTITY_EVENTS_TOPIC` (default `identity.events`) and SHALL apply each event in one statement, so a replay changes nothing more.

#### Scenario: The user's saved searches are deleted
- **WHEN** a `UserErased` event is consumed for a user with 3 saved searches
- **THEN** zero `saved_searches` rows of that user remain and `ListSavedSearches` for a new session of that id returns none
- **VERIFIED BY**: team-search `internal/store` `TestDeleteByUserRemovesAllRows_Postgres`

#### Scenario: Other users' saved searches are untouched
- **WHEN** a `UserErased` event for user A is consumed and user B has 2 saved searches
- **THEN** both rows of B remain
- **VERIFIED BY**: team-search `internal/store` `TestDeleteByUserKeepsOtherUsers_Postgres`

#### Scenario: A user with no saved searches is a no-op
- **WHEN** a `UserErased` event is consumed for a user with no rows
- **THEN** the handler returns no error and nothing is published to the DLQ
- **VERIFIED BY**: team-search `internal/events` `TestErasureUnknownUserIsNoOp`

#### Scenario: A replayed event changes nothing
- **WHEN** the same `UserErased` event is delivered twice
- **THEN** the second delivery returns no error and no row of the user exists
- **VERIFIED BY**: team-search `internal/events` `TestErasureReplayIsIdempotent`

#### Scenario: Other identity events and other topics are ignored
- **WHEN** a `UserStatusChanged` event is consumed, or a `UserErased` record is produced to a topic other than `identity.events`
- **THEN** no saved search is deleted and nothing is published to the DLQ
- **VERIFIED BY**: team-search `internal/events` `TestErasureIgnoresOtherEventTypes`

#### Scenario: A user cannot erase another user's saved searches
- **WHEN** a signed-in user calls `DeleteSavedSearch` with the id of another user's saved search
- **THEN** the call fails `NotFound` and the row remains
- **VERIFIED BY**: team-search `internal/rpc` `TestSavedSearchOwnerIsolation`

#### Scenario: A malformed event goes to the DLQ without retry
- **WHEN** a record on `identity.events` is not a valid `EventEnvelope`, or a `UserErased` payload has an empty `user_id`
- **THEN** the record is published to `identity.events.search.dlq` without retry and no row changes
- **VERIFIED BY**: team-search `internal/events` `TestErasureMalformedEventIsPermanent`

#### Scenario: A store failure rolls back and is retried
- **WHEN** the delete fails because Postgres is unavailable
- **THEN** the record is retried within the retry budget and the erasure completes once the database returns, with the DLQ empty
- **VERIFIED BY**: team-search `internal/app` `TestErasureStoreFailureIsRetried`

#### Scenario: The erased id is not logged
- **WHEN** the consumer handles a `UserErased` event
- **THEN** the log holds a count and a keyed fingerprint and no line contains the raw user id
- **VERIFIED BY**: team-search `internal/events` `TestErasureLogsNoRawUserID`

#### Scenario: Saved searches are gone end to end
- **GIVEN** a user with a saved search and an erasure completed by identity
- **WHEN** the `UserErased` event reaches team-search
- **THEN** within 60 seconds the user's `saved_searches` rows are gone
- **VERIFIED BY**: platform-e2e/tests/e2e/features/search/search_user_erasure.feature::Saved searches are gone end to end
