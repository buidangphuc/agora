## MODIFIED Requirements

### Requirement: A one-off replay command backfills listing status

`analytics` SHALL provide the command `listing-replay` (`cmd/listing-replay`) that reads `KAFKA_LISTING_TOPIC` from the
earliest offset to the end offsets captured at start, on its own consumer group `KAFKA_LISTING_REPLAY_GROUP` that is
different from `KAFKA_LISTING_CONSUMER_GROUP`, upserts every decodable `ListingChanged` through the normal decoder and
upsert, and exits 0 when done. A listing whose newest event is `CHANGE_TYPE_DELETED` SHALL end with status `LISTING_STATUS_DELETED`, including a listing deleted before this change. It SHALL NOT be started by the service and SHALL NOT be an enable flag. It SHALL NOT move
the offsets of the live group. It SHALL be safe to run more than once.
It SHALL always end. WHEN no record of an unfinished partition came for 20 s while the group has all unfinished partitions
assigned, it SHALL ask the broker for the end offsets again: an error SHALL fail the command, and an answer SHALL end it with
exit 0 and one WARN per unfinished partition with the last offset seen and the end offset. WHEN an unfinished partition is not
assigned for 2 minutes, or the group session is lost, the command SHALL fail.

#### Scenario: After replay every listing with a status event has its status in the export

- **WHEN** a warehouse holds rows for listings `L1..L3` with null `status`, `listing.events` holds a status-bearing `ListingChanged` for each, `listing-replay` runs to completion and the next export cycle completes
- **THEN** `listing_sellers.parquet` has exactly one row per listing and each `status` equals the enum name of that listing's newest event
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/listing_replay_test.go` `TestListingReplay_FillsStatusForAllListings`, `e2e/tests/e2e/features/featurestore/item_attributes.feature` "After replay every listing with a status event has its status in the export"

#### Scenario: Replay does not touch the live consumer group

- **WHEN** `listing-replay` runs
- **THEN** the committed offsets of `KAFKA_LISTING_CONSUMER_GROUP` are identical before and after, and the replay group differs from it
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/listing_replay_test.go` `TestListingReplay_UsesOwnGroup`

#### Scenario: Replay twice is idempotent

- **WHEN** `listing-replay` runs a second time over the same topic
- **THEN** the table has the same rows with the same values and the command exits 0
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/listing_replay_test.go` `TestListingReplay_Idempotent`

#### Scenario: Replay does not regress a newer live status

- **WHEN** a row has `LISTING_STATUS_BANNED` at T2 and replay consumes an older event `LISTING_STATUS_PUBLISHED` at T1 < T2
- **THEN** the stored `status` remains `LISTING_STATUS_BANNED`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/listing_replay_test.go` `TestListingReplay_DoesNotRegressNewerRow`

#### Scenario: Replay fails when the broker is unreachable

- **WHEN** `listing-replay` cannot reach the broker or the warehouse
- **THEN** it exits non-zero with an error and leaves the table unchanged
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/listing_replay_test.go` `TestListingReplay_BrokerDownExitsNonZero`

#### Scenario: Replay skips a malformed record and continues

- **WHEN** the topic holds an undecodable record between two valid events
- **THEN** both valid events are applied, the bad record is logged without ids and counted, and the command exits 0
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/listing_replay_test.go` `TestListingReplay_SkipsMalformedRecord`

#### Scenario: Replay re-derives DELETED for a listing deleted earlier

- **WHEN** a warehouse holds a row for `L1` with null `status` (seeded by a test fixture that upserts through the warehouse writer, or in e2e by running the pre-change `analytics` decoder, see task 4.1; written as the previous decoder wrote it from a `CHANGE_TYPE_DELETED` event at T2), `listing.events` holds `L1`'s `CREATED` event at T1 and `DELETED` event at T2, `listing-replay` runs to completion and the next export cycle completes
- **THEN** `listing_sellers.parquet` has exactly one row for `L1` with `status = LISTING_STATUS_DELETED` and `updated_at = T2`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/listing_replay_test.go` `TestListingReplay_RederivesDeletedStatus`, `contexts/analytics/analytics/internal/app/listing_replay_test.go` `TestListingReplay_RederivesDeletedStatus`

#### Scenario: Replay of a listing whose delete event is no longer on the topic leaves it unchanged

- **WHEN** a row for `L2` has null `status` and `listing.events` holds no event for `L2` (retention expired) and replay runs
- **THEN** the row of `L2` is unchanged (status still null) and the command exits 0
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/listing_replay_test.go` `TestListingReplay_ExpiredDeleteEventLeavesRowUnchanged`

#### Scenario: Replay ends behind a transaction marker

- **WHEN** the last offset of `listing.events` is the marker of a committed transaction with 2 events and `listing-replay` runs
- **THEN** both events are applied, the command exits 0, and one WARN names the partition, its last offset seen and its end offset
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/listing_replay_test.go` `TestListingReplay_EndsBehindATransactionMarker`

#### Scenario: Silence before the assignment does not end the replay

- **WHEN** an unfinished partition is not assigned and no record comes
- **THEN** the replay goes on until 2 minutes have passed and then fails
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/listing_replay_progress_test.go` `TestReplayProgress_SilenceBeforeTheAssignmentIsNotTheEnd`

#### Scenario: Silence after the assignment ends the replay

- **WHEN** all unfinished partitions are assigned and no record comes for 20 s
- **THEN** the replay asks the broker once and ends
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/listing_replay_progress_test.go` `TestReplayProgress_SilenceAfterTheAssignmentIsTheEnd`

#### Scenario: A broker that does not answer fails a silent replay

- **WHEN** no record comes for 20 s and the broker does not answer the offset request
- **THEN** the command exits non-zero with that error
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/listing_replay_progress_test.go` `TestReplayProgress_AFailingLookupIsAnError`

#### Scenario: A lost group session fails the replay

- **WHEN** the broker becomes unreachable after the assignment and the group session ends in a dial timeout
- **THEN** the command exits non-zero with that error, and the lost partitions do not count as assigned
- **VERIFIED BY**: `contexts/analytics/analytics/internal/app/listing_replay_poll_test.go` `TestReplayPoll_ALostGroupSessionIsAnError`
