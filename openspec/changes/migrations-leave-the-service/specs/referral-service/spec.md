## MODIFIED Requirements

### Requirement: The schema is one initial migration that also holds the share links

The initial migration of `referral`, `contexts/growth/migrations/referral/0001_init`, SHALL create the referral tables, `referral_outbox_events` and `share_links` in `referral_db` with their defaults, checks and indexes. The schema, its privileges and its rows SHALL equal those of the former referral and sharing migrations applied to one database. A database migrated by an older version SHALL be recreated; no upgrade path exists, because nothing runs in production.

#### Scenario: The initial migration sets defaults, checks and indexes
- **WHEN** the migration runs on an empty database, a referral and a reward are inserted without a status, and each status is then set to an unknown value
- **THEN** the referral is `ATTRIBUTED`, the reward is `PENDING`, both unknown values are refused, and the indexes on the reward release columns and on the share link target exist
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestInitialMigrationSetsDefaultsChecksAndIndexes`
