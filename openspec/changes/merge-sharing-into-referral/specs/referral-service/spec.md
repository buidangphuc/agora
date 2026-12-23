## ADDED Requirements

### Requirement: The schema is one initial migration that also holds the share links

team-referral SHALL embed exactly one migration, `internal/store/migrations/0001_init`, which creates the referral tables, `referral_outbox_events` and `share_links` in `referral_db` with their defaults, checks and indexes. The schema, its privileges and its rows SHALL equal those of the former team-referral and team-sharing migrations applied to one database. A database migrated by an older version SHALL be recreated; no upgrade path exists, because nothing runs in production.

#### Scenario: The initial migration sets defaults, checks and indexes
- **WHEN** the migration runs on an empty database, a referral and a reward are inserted without a status, and each status is then set to an unknown value
- **THEN** the referral is `ATTRIBUTED`, the reward is `PENDING`, both unknown values are refused, and the indexes on the reward release columns and on the share link target exist
- **VERIFIED BY**: `team-referral/internal/store` `TestInitialMigrationSetsDefaultsChecksAndIndexes`

### Requirement: The reward ledger and the summary show the reward state in xu

`ListReferralRewards` SHALL return the caller's rewards in status `PENDING` or `RELEASED`, newest first, each with `status`, `amount` in xu and `release_at`; `VOID` rewards SHALL be omitted. `GetMyReferral.pending_xu` and `released_xu` SHALL be computed from the caller's own rewards only. The summary SHALL NOT be derived from rows of another user.

#### Scenario: Pending and released totals are separate
- **WHEN** `alice` has one `PENDING` reward of 10000 and two `RELEASED` rewards of 10000 and calls `GetMyReferral`
- **THEN** `pending_xu` is 10000, `released_xu` is 20000 and `rewards_total` is 20000
- **VERIFIED BY**: `team-referral/internal/referral` `TestSummarySplitsPendingAndReleased`

#### Scenario: A void reward is not listed
- **WHEN** `alice` has one `VOID`, one `PENDING` and one `RELEASED` reward and lists rewards
- **THEN** the response holds two rewards, with statuses `PENDING` and `RELEASED`, and no `VOID`
- **VERIFIED BY**: `team-referral/internal/referral` `TestListRewardsOmitsVoid`

#### Scenario: Another user's rewards never appear in the summary
- **WHEN** `bob` calls `GetMyReferral` and `ListReferralRewards` while `alice` has pending and released rewards
- **THEN** `bob` sees `pending_xu` 0, `released_xu` 0 and an empty list
- **VERIFIED BY**: `team-referral/internal/rpc` `TestSummaryScopedToPrincipal`

## REMOVED Requirements

### Requirement: The reward ledger and summary show state in xu

**Reason**: its scenario about rewards from before migration `002` goes with the old migration files.
**Migration**: "The reward ledger and the summary show the reward state in xu" keeps every other scenario.
