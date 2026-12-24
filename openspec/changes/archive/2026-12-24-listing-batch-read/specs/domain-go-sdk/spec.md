## MODIFIED Requirements

### Requirement: Page sizes use the SDK clamp and cursors keep their format

`ListListings`, `ListMyListings` and `ListModerationQueue` SHALL clamp the requested page size with `pagination.Clamp(size, 50, 100)`: a size of 0 or less gives 50 and a size above 100 gives 100. The keyset cursors of `ListMyListings` (the last listing id) and of the moderation queue (the opaque `(submitted_at, id)` cursor) SHALL keep their format, so a cursor issued before the move to the SDK SHALL still be accepted. The cursor of `ListListings` is specified in `listing-read-visibility`. A cursor that the store did not issue SHALL return `InvalidArgument`.

#### Scenario: Domain SDK: Page size defaults and caps
- **WHEN** ListListings is called with page size 0, 100, 101 and -5 over 150 published listings
- **THEN** the page lengths are 50, 100, 100 and 50
- **VERIFIED BY**: `listing` `internal/store` `TestPageSizeClamp`

#### Scenario: Domain SDK: A cursor issued before the migration is still accepted
- **WHEN** ListMyListings is called with the listing-id cursor value and ListModerationQueue with a cursor string captured from the pre-migration code
- **THEN** both return the page that follows the cursor with the same ordering as before
- **VERIFIED BY**: `listing` `internal/store` `TestExistingCursorFormatsAccepted`

#### Scenario: Domain SDK: A malformed queue cursor is rejected
- **WHEN** an admin calls ListModerationQueue with cursor `not-a-cursor`
- **THEN** the RPC returns `InvalidArgument`
- **VERIFIED BY**: `listing` `internal/rpc` `TestListModerationQueueInvalidCursor`

### Requirement: The binary applies migrations and the outbox table has the SDK v1 shape

The service binary SHALL provide the subcommand `migrate up` (SDK `pkg/migrate` over embedded migrations), which is the only way schema changes are applied: `app.Run` SHALL NOT run, create or alter any migration or table at boot, in any `ENV`. `server migrate up` SHALL load only `Runtime` and `Postgres` settings (so it needs `ENV` and `DATABASE_URL` and does not need `GRPC_PORT` or any Kafka, audit or storage variable), apply the embedded `internal/store/migrations/*.sql` with `migrate.Up`, and exit 0 when nothing is pending. Migration `0001_init` SHALL create `outbox_events` in the shape of `outbox.SchemaSQL("outbox_events")`, and `0002_newest_first_index` SHALL add the index of the newest-first list. Each SHALL have a down file, and the down files run in reverse order SHALL remove the whole schema of the service. Rows that are `pending` SHALL be published by the SDK relayer in `seq` order per listing id. An unreachable database SHALL make `migrate up` exit non-zero.

#### Scenario: Domain SDK: Migrations build the v1 outbox on an empty database
- **WHEN** `migrate up` runs against an empty database
- **THEN** `outbox_events` has the columns `topic`, `traceparent` and `seq` (NOT NULL, default from the sequence) and the indexes `outbox_events_agg_idx` and `outbox_events_pending_idx`, and `schema_migrations` is at 2
- **VERIFIED BY**: `listing` `internal/store` `TestMigrateUpBuildsV1Outbox`

#### Scenario: Domain SDK: Pending rows are relayed in seq order
- **WHEN** 5 rows of 2 listings are `pending` and the service starts
- **THEN** all 5 are published to `listing.events` in `seq` order per listing id
- **VERIFIED BY**: `listing` `internal/app` `TestPendingRowsArePublishedInSeqOrder`

#### Scenario: Domain SDK: Boot does not migrate
- **WHEN** `app.Run` starts against an empty database and is cancelled after 3 s
- **THEN** the database still has no table (no `schema_migrations`, no `outbox_events`) and `Run` has created none
- **VERIFIED BY**: `listing` `internal/app` `TestRunDoesNotMigrate`

#### Scenario: Domain SDK: The migrate subcommand applies the schema
- **WHEN** the binary entry point runs with arguments `migrate up` and only `ENV=local` and `DATABASE_URL` set, against an empty database
- **THEN** it exits 0 and `schema_migrations` is at 2
- **VERIFIED BY**: `listing` `internal/app` `TestMigrateUpSubcommandAppliesSchema`

#### Scenario: Domain SDK: A second migrate up changes nothing
- **WHEN** `migrate up` runs twice in a row
- **THEN** the second run exits 0 and `schema_migrations` and the table contents are unchanged
- **VERIFIED BY**: `listing` `internal/store` `TestMigrateUpIsIdempotent`

#### Scenario: Domain SDK: Migrate without a database fails
- **WHEN** `migrate up` runs with `DATABASE_URL` pointing at a closed port
- **THEN** it returns an error and the exit status is non-zero
- **VERIFIED BY**: `listing` `internal/app` `TestMigrateFailsWithoutDatabase`
