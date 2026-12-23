# eval-batches Specification

## Purpose
TBD - created by archiving change ai-safety-integrity. Update Purpose after archive.

## Requirements

### Requirement: A batch never stores an erased user's items

`CreateBatch` SHALL read the `user_hmac` of every drawn trace from the snapshot, and inside the transaction that inserts the batch and its items SHALL take the shared ingest lock of each distinct non-empty `user_hmac` (the lock the erasure takes exclusively) and SHALL skip every item, and every double of it, whose user has an erasure tombstone. A batch smaller than the requested `size` SHALL be stored normally; `GetBatchReport.size` (stored ordinary items) SHALL show the shortfall. Gold and consensus items, which carry no buyer attribution, SHALL be unaffected. `CreateBatch` SHALL remain restricted to scope `eval.admin`.

#### Scenario: An erasure committed during the fetch leaves no item
- **GIVEN** a snapshot of 5 real traces of buyer U among 20 drawn and an erasure of U that commits after the draw and before the insert
- **WHEN** `CreateBatch` inserts the batch
- **THEN** no `eval_items` row for U's traces exists and GetBatchReport shows size 15
- **VERIFIED BY**: team-eval internal/rpc TestCreateBatchSkipsUserErasedAfterDraw

#### Scenario: An erasure waits for an insert in flight and then deletes its rows
- **WHEN** a `CreateBatch` insert transaction holding U's ingest lock is running and an erasure of U starts
- **THEN** the erasure blocks until the insert commits, then deletes the inserted items of U's traces
- **VERIFIED BY**: team-eval internal/store TestCreateBatchLockOrdersWithErasure_Postgres

#### Scenario: A batch of users who are not erased is unchanged
- **WHEN** no drawn trace belongs to an erased user
- **THEN** the batch holds the requested size and every drawn trace is stored
- **VERIFIED BY**: team-eval internal/rpc TestCreateBatchWithoutErasedUsersStoresAll

#### Scenario: Synthetic and gold items take no lock and are kept
- **WHEN** a batch holds synthetic traces, hand gold items and consensus gold items and another user is erased
- **THEN** all of them are stored and no per-user lock is taken for them
- **VERIFIED BY**: team-eval internal/rpc TestCreateBatchKeepsSyntheticAndGold

#### Scenario: Several items of one user take one lock
- **WHEN** 5 drawn traces belong to the same `user_hmac`
- **THEN** the lock is taken once and the order of locks over several users is sorted by `user_hmac`
- **VERIFIED BY**: team-eval internal/store TestCreateBatchLocksDistinctUsersInSortedOrder

#### Scenario: A double of a skipped item is skipped
- **WHEN** a double of an item whose user is erased was drawn
- **THEN** neither the item nor its double is stored
- **VERIFIED BY**: team-eval internal/rpc TestCreateBatchSkipsDoublesOfErasedUsers

#### Scenario: A non-admin cannot create a batch
- **WHEN** a labeller with only `eval.label` calls `CreateBatch`
- **THEN** the call fails PERMISSION_DENIED, no lock is taken and no batch row exists
- **VERIFIED BY**: team-eval internal/rpc TestCreateBatchRequiresAdminBeforeAnyLock

#### Scenario: A store failure while locking stores nothing
- **WHEN** taking a user's lock fails inside the insert transaction
- **THEN** the call fails INTERNAL and neither a batch row nor an item row exists
- **VERIFIED BY**: team-eval internal/store TestCreateBatchLockFailureRollsBack_Postgres
