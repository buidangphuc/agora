## ADDED Requirements

### Requirement: A release undoes a commit, and each is one transaction

`CommitReservation` and `ReleaseReservation` SHALL each run in one database transaction. Commit SHALL run `UPDATE voucher_reservations SET status = 'committed' WHERE reservation_id = $1 AND status = 'reserved'` returning the voucher id, and SHALL increment `vouchers.used` by 1 in the same transaction only when that update changed a row. Release SHALL lock the hold, set it to `released` whether it was reserved or committed, and SHALL lower `vouchers.used` by 1 in the same transaction only when it was committed. Release SHALL NOT read the end date or the state of the voucher: a voucher that comes back keeps its own end date. A commit of an already committed hold SHALL return `committed=true` with no second increment; a commit of a released or unknown hold SHALL return `committed=false`; a release of an already released hold SHALL return `released=true` and change nothing; a release of an unknown id SHALL return `released=false`. Whatever the order of a commit and a release of one hold, it SHALL end `released` with the `used` of before. `used` SHALL never be below 0.

#### Scenario: Concurrent commits increment once
- **WHEN** 10 `CommitReservation` calls for the same reserved hold run concurrently
- **THEN** all 10 return `committed=true` and `used` is exactly 1
- **VERIFIED BY**: Postgres `contexts/growth/promotion/internal/voucher/voucher_concurrency_test.go` `TestConcurrentCommitIncrementsOnce`; unit `contexts/growth/promotion/internal/voucher` `TestCommitIdempotentAndRelease`

#### Scenario: Commit racing release has one winner
- **WHEN** `CommitReservation` and `ReleaseReservation` run concurrently for one reserved hold, repeated 50 times
- **THEN** in every run the release returns `released=true`, the final status is `released` and `used` is 0, whether the commit returned true or false
- **VERIFIED BY**: Postgres `contexts/growth/promotion/internal/voucher/voucher_concurrency_test.go` `TestCommitReleaseRaceHasOneWinner`

#### Scenario: A failed increment rolls the commit back
- **WHEN** the `used` increment fails inside `CommitReservation`
- **THEN** the call returns an error and the hold is still `reserved`
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher` `TestCommitRollsBackWhenIncrementFails`

#### Scenario: Release of a committed hold gives its use back
- **WHEN** `ReleaseReservation` is called twice for the committed hold of a voucher with a quota of 1 and a limit of 1 per buyer
- **THEN** both return `released=true`, `used` falls once from 1 to 0, and the same buyer can reserve the voucher again
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher/voucher_test.go` `TestReleaseGivesACommittedUseBack`; Postgres `contexts/growth/promotion/internal/voucher/voucher_concurrency_test.go` `TestReleasesAtOnceGiveOneUseBack`

#### Scenario: A voucher that comes back can be of no use
- **WHEN** the committed hold of a voucher that has ended, was stopped or was archived is released
- **THEN** the release returns `released=true` with the use back, and a new reservation of the voucher is refused as before
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher/voucher_test.go` `TestAReturnedVoucherKeepsItsEndDate`

#### Scenario: A failed count rolls the release back
- **WHEN** the change of `used` fails inside `ReleaseReservation` of a committed hold
- **THEN** the call returns an error, and the hold is still `committed`
- **VERIFIED BY**: Postgres `contexts/growth/promotion/internal/voucher/voucher_concurrency_test.go` `TestAFailedReleaseLeavesTheHoldCommitted`

#### Scenario: Commit of a released or unknown hold is refused
- **WHEN** `CommitReservation` is called for a released hold and for an id that never existed
- **THEN** both return `committed=false` and `used` is unchanged
- **VERIFIED BY**: unit `contexts/growth/promotion/internal/voucher` `TestCommitIdempotentAndRelease`

## REMOVED Requirements

### Requirement: Commit and release are one conditional transaction

**Reason**: A release of a committed hold no longer is refused: it gives the use back (decision D1).

**Migration**: "A release undoes a commit, and each is one transaction" of this capability.
