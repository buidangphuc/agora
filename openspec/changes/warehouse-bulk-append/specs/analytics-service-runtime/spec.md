## ADDED Requirements

### Requirement: A batch append looks its event ids up once
`Write` and `WriteOrderFacts` SHALL read the stored event ids of a batch with one query and SHALL insert, in the same transaction, one row for each `event_id` that is neither stored nor repeated earlier in the batch. A batch SHALL be stored completely or not at all, and the skipped tracking duplicates SHALL be counted in `duplicates_skipped`.

#### Scenario: A batch on a large table stays inside the write bound
- **WHEN** a batch of 500 new tracking records and a batch of 500 new order facts are written to tables of 1,000,000 rows
- **THEN** each write completes in under 5 s and adds 500 rows
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/bulk_append_test.go` `TestBatchOnALargeTableStaysInsideTheWriteBound`

#### Scenario: The first of two rows with one event id is stored
- **WHEN** a batch holds event `e1` twice with different listings, and `e0`, which is already stored
- **THEN** the table holds the stored `e0` unchanged and the first `e1`, and for tracking `duplicates_skipped` increases by 2
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/bulk_append_test.go` `TestBatchKeepsTheFirstRowOfAnEventID`

#### Scenario: A failure in the middle of a batch stores nothing
- **WHEN** the second row of a batch cannot be inserted
- **THEN** the write returns an error, the table and the duplicate counter are unchanged, and the same batch is stored once the cause is gone
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/bulk_append_test.go` `TestBatchFailureInTheMiddleStoresNothing`

#### Scenario: A late event of an erased user is stored once under the pseudonym
- **WHEN** a batch holds a late tracking event of an erased user twice, and is delivered again
- **THEN** the table holds one row for it, with the pseudonym in place of the user, session and anonymous ids and no properties or GA client id
- **VERIFIED BY**: `contexts/analytics/analytics/internal/warehouse/duckdb/bulk_append_test.go` `TestBatchStoresALateEventOfAnErasedUserOnceUnderThePseudonym`
