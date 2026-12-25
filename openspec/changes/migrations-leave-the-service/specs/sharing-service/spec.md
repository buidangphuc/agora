## MODIFIED Requirements

### Requirement: The service always uses Postgres and has no in-memory mode

`referral` SHALL store every share link in Postgres. `config.Load` SHALL return an error naming `DATABASE_URL` when it is unset or empty, in every `ENV` including `local` and `test`, and the service SHALL NOT supply a default DSN. `app.Run` SHALL return an error, without opening the gRPC listener, when the database does not answer a ping within 5 seconds (`postgres.Open`), in every `ENV` including `local`. Non-test code SHALL NOT contain an in-memory share-link repository, a call to `postgres.OpenOrLocal`, or any environment variable that switches the database on or off; `DATABASE_ENABLED` SHALL NOT be read. An in-memory repository SHALL exist only in `_test.go` files or in `internal/store/fake`, which production code does not import.

#### Scenario: Missing DATABASE_URL is refused in every ENV
- **WHEN** `config.Load` runs with `GRPC_PORT=50099`, an empty `DATABASE_URL`, and `ENV` set in turn to `local`, `test`, `staging` and `prod`
- **THEN** each call returns an error that names `DATABASE_URL`
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestLoadRequiresDatabaseURLInEveryEnv`

#### Scenario: No default DSN is compiled in
- **WHEN** `config.Load` runs with `ENV=local`, `GRPC_PORT=50099` and `DATABASE_URL` unset
- **THEN** it returns an error, and no `Settings` field holds a `postgres://` value
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestLoadHasNoDefaultDSN`

#### Scenario: Unreachable database fails boot locally
- **WHEN** `app.Run` starts with `ENV=local` and `DATABASE_URL` pointing at a closed port
- **THEN** it returns an error within 6 seconds and no TCP listener is open on `GRPC_PORT`
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestBootFailsWhenDatabaseUnreachableEvenLocally`

#### Scenario: Unreachable database fails boot outside local
- **WHEN** `app.Run` starts with `ENV=staging` and `DATABASE_URL` pointing at a closed port
- **THEN** it returns an error and no TCP listener is open on `GRPC_PORT`
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestBootFailsWhenDatabaseUnreachableOutsideLocal`

#### Scenario: The removed enable flag is ignored
- **WHEN** `config.Load` runs with `DATABASE_ENABLED=false`, `ENV=local`, `GRPC_PORT=50099` and a valid `DATABASE_URL`, and again with `DATABASE_ENABLED=false` and no `DATABASE_URL`
- **THEN** the first call succeeds with the URL from `DATABASE_URL`, and the second returns an error naming `DATABASE_URL`
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestDatabaseEnabledFlagIsIgnored`

#### Scenario: Production source has no in-memory store or local fallback
- **WHEN** every non-test `.go` file under `referral`, except `internal/store/fake`, is scanned for `InMemory`, `OpenOrLocal` and the string `DATABASE_ENABLED`
- **THEN** no file matches
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestNoInMemoryStoreOrFallbackInProductionSource`

#### Scenario: A running service persists links in Postgres
- **WHEN** a link is created through the service wired to a throwaway Postgres database with the migrations applied, and a second service instance on the same database resolves the code
- **THEN** the second instance returns the same target and `click_count` 1
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestPostgresCreateResolveAcrossInstances`

### Requirement: Health reports the database and boot does not migrate

`app.Run` SHALL register a `postgres` check with `healthx` so that the readiness health service (empty service name) report `SERVING` while the database answers and `NOT_SERVING` within one probe interval after it stops answering, and SERVING again after it returns; the `liveness` health service SHALL stay `SERVING` whatever the database state. `app.Run` SHALL NOT apply migrations: it SHALL NOT create `share_links` or write `schema_migrations` in an empty database. On shutdown (SIGINT or SIGTERM, modelled by cancelling the context) the service SHALL report NOT_SERVING, stop the gRPC server within `SHUTDOWN_GRACE`, and close the pool.

#### Scenario: Database loss flips health to NOT_SERVING
- **WHEN** the database of a running service is stopped
- **THEN** within `healthx.DefaultInterval` plus 1 second the `grpc.health.v1` status of the empty service name is `NOT_SERVING` and the status of service `liveness` is `SERVING`
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestHealthReportsDatabaseDown`

#### Scenario: Health recovers when the database returns
- **WHEN** the database of a service reporting NOT_SERVING answers pings again
- **THEN** within `healthx.DefaultInterval` plus 1 second the status is `SERVING`
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestHealthRecoversWhenDatabaseReturns`

#### Scenario: Boot does not apply migrations
- **WHEN** `app.Run` starts against an empty database with reachable credentials
- **THEN** the table `share_links` does not exist and `schema_migrations` is empty after boot
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestBootBinaryNeverMigrates`

#### Scenario: Shutdown stops the server within the grace period
- **WHEN** the context passed to `app.Run` is cancelled while no call is in flight
- **THEN** `app.Run` returns nil within `SHUTDOWN_GRACE` and the listener port refuses new connections
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestShutdownWithinGrace`

#### Scenario: Migrations apply cleanly to an empty database
- **WHEN** the migrations run on an empty throwaway database, and then a link with a creator is stored
- **THEN** the `share_links` table has the columns `short_code`, `target_type`, `target_id`, `utm`, `og_title`, `og_description`, `og_image_url`, `click_count`, `created_at`, `created_by`
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestMigrationsApply`
