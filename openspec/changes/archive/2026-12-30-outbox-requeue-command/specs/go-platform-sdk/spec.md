## ADDED Requirements

### Requirement: Parked outbox rows can be listed and requeued by a command
`outbox.Store.ListParked(ctx, filter, limit)` SHALL return at most `limit` parked rows that match the filter, oldest first, each with event id, topic, event type, attempts, error and creation time, and SHALL NOT return the payload or the aggregate id. `Store.CountParked(ctx, filter)` SHALL return the number of matching parked rows. `RequeueFilter` SHALL select by event id, topic and a part of the error. The command `packages/go/cmd/outbox-requeue` SHALL take `-table` and exactly one of `-event-id`, `-topic`, `-error-contains` and `-all`, SHALL read the database from `DATABASE_URL`, and SHALL print the matching rows and their number as one JSON line. It SHALL change rows only with `-apply`, and then only parked ones.

#### Scenario: The parked rows of a filter are listed oldest first
- **WHEN** a table holds parked, pending and published rows and `ListParked` is called with a filter and a limit
- **THEN** it returns the matching parked rows only, oldest first and at most as many as the limit, and `CountParked` returns the number of all matching rows
- **VERIFIED BY**: `packages/go/pkg/outbox/parked_test.go` `TestListParkedReturnsMatchingRowsOldestFirst`

#### Scenario: A run without -apply changes nothing
- **WHEN** the command runs with a selector and without `-apply`
- **THEN** it prints the matching rows and their number, and every row keeps its status, attempts and error
- **VERIFIED BY**: `packages/go/cmd/outbox-requeue/main_test.go` `TestDryRunShowsTheRowsAndChangesNothing`

#### Scenario: A run with -apply requeues the matching parked rows
- **WHEN** the command runs with a selector and `-apply`
- **THEN** the matching parked rows are pending with 0 attempts and no error, and published rows, rows that are backing off and other parked rows are unchanged
- **VERIFIED BY**: `packages/go/cmd/outbox-requeue/main_test.go` `TestApplyRequeuesOnlyTheMatchingParkedRows`

#### Scenario: A missing or second selector is refused
- **WHEN** the command runs without `-table`, without a selector, with an empty selector value or with two selectors
- **THEN** it exits with 2 before it opens the database
- **VERIFIED BY**: `packages/go/cmd/outbox-requeue/main_test.go` `TestBadFlagsExitWith2`

#### Scenario: The output names no person
- **WHEN** a parked row has a payload and an aggregate id
- **THEN** neither is in the output of the command
- **VERIFIED BY**: `packages/go/cmd/outbox-requeue/main_test.go` `TestOutputHoldsNoPayloadAndNoAggregateID`

#### Scenario: A failed database access is an error
- **WHEN** `DATABASE_URL` is empty, or the table does not exist
- **THEN** the command exits with 1 and says why
- **VERIFIED BY**: `packages/go/cmd/outbox-requeue/main_test.go` `TestDatabaseErrorsExitWith1`
