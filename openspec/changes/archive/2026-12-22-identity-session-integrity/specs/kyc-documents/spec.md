## ADDED Requirements

### Requirement: Abandoned upload grants are swept

The team-verification retention sweeper SHALL, on every tick, delete every upload grant with `used_at IS NULL` whose `expires_at` is more than 1 hour in the past: the stored object first, then the grant row. An object that is already absent SHALL count as deleted. When the object delete fails the grant row SHALL be kept and retried on the next tick. A grant with `used_at` set, and a grant expired 1 hour or less ago, SHALL NOT be touched. The sweep SHALL delete the row only while `used_at IS NULL`, so a concurrent submission that uses the grant keeps it.

#### Scenario: An expired unsubmitted grant and its object are removed
- **WHEN** a grant was issued, its object uploaded, never submitted, and the sweeper runs 2 hours after its expiry
- **THEN** the object no longer exists in the bucket and the grant row is gone
- **VERIFIED BY**: team-verification `internal/retention` `TestSweepsAbandonedGrantAndObject`

#### Scenario: A grant expired less than an hour ago is kept
- **WHEN** the sweeper runs 59 minutes after the grant expired
- **THEN** the grant row and object still exist
- **VERIFIED BY**: team-verification `internal/retention` `TestAbandonedGrantInsideMarginKept`

#### Scenario: A submitted grant is never swept
- **WHEN** a grant with `used_at` set is older than 1 day and the sweeper runs
- **THEN** its row and object still exist
- **VERIFIED BY**: team-verification `internal/retention` `TestUsedGrantNeverSwept`

#### Scenario: Object delete failure keeps the row and is retried
- **WHEN** the storage delete fails for an abandoned grant
- **THEN** the grant row remains and the next sweep deletes object and row
- **VERIFIED BY**: team-verification `internal/retention` `TestAbandonedGrantRetriedAfterStorageFailure`

#### Scenario: A grant whose object was never uploaded is removed
- **WHEN** an expired unsubmitted grant has no object in the bucket
- **THEN** the sweep succeeds and the grant row is gone
- **VERIFIED BY**: team-verification `internal/retention` `TestAbandonedGrantWithoutObjectRemoved`

#### Scenario: A grant used during the sweep survives
- **WHEN** a submission marks the grant used between the sweeper's selection and its row delete
- **THEN** the grant row is not deleted
- **VERIFIED BY**: team-verification `internal/store` `TestDeleteAbandonedGrantSkipsUsed`
