## ADDED Requirements

### Requirement: The database is always on and identity never migrates

`app.Run` SHALL open Postgres with `postgres.Open` and SHALL return an error, in every ENV, when the database is unreachable. The service SHALL NOT apply migrations at boot. The initial migration SHALL create `identity_outbox_events` in the shape of the SDK outbox schema. The server binary SHALL NOT link the in-memory fakes of `internal/store/storetest`.

#### Scenario: An unreachable database fails boot locally
- **WHEN** `app.Run` starts with `ENV=local` and a `DATABASE_URL` pointing at a closed port
- **THEN** it returns an error within 10 s and nothing listens on the gRPC or JWKS port
- **VERIFIED BY**: `identity` `internal/app` `TestRunFailsWhenDatabaseUnreachable`

#### Scenario: The server binary does not link the in-memory fakes
- **WHEN** `go list -deps ./cmd/server` runs
- **THEN** the output contains no package path ending in `storetest`
- **VERIFIED BY**: `identity` `internal/app` `TestServerBinaryExcludesFakes`

#### Scenario: The service never migrates at boot
- **WHEN** `app.Run` starts against an empty Postgres that no one migrated
- **THEN** the `users` table does not exist and `schema_migrations` is empty after `Run` has started and been cancelled
- **VERIFIED BY**: `identity` `internal/app` `TestRunDoesNotMigrate`

#### Scenario: The outbox table has the SDK shape
- **WHEN** the initial migration has run and a second table is created with `outbox.SchemaSQL`
- **THEN** `identity_outbox_events` has the same columns, types, nullability and defaults as that table, and the same status, aggregate and pending indexes
- **VERIFIED BY**: `identity` `internal/store` `TestOutboxTableMatchesSDKSchema`

#### Scenario: The initial migration is reversible
- **WHEN** every migration runs up, then down in reverse order, then up again
- **THEN** the ten identity tables exist after each up, the nine tables of the initial migration after the down of `0002`, and none after the last down
- **VERIFIED BY**: `identity` `internal/store` `TestMigrationsApplyUpDownUp`

### Requirement: identity loads its settings from the environment without dependency flags

`config.Load` SHALL read the SDK groups `Runtime`, `GRPC`, `Postgres`, `OTel`, `Kafka`, `Outbox`, `Audit` and `LogKeyFP` and the service groups for `IDENTITY_EVENTS_TOPIC`, the JWT and JWKS settings, `SEED_ADMIN_*`, `PASSWORD_RESET_EXPOSE_TOKEN`, the retention durations and the outbox purge (`OUTBOX_PURGE_RETENTION`, `OUTBOX_PURGE_INTERVAL`). `UPSTREAM_AUDIT_ADDR` SHALL be required in every ENV (the audit client is an upstream the service uses; no fallback mode). `ENV`, `GRPC_PORT`, `DATABASE_URL`, `JWT_PRIVATE_KEY` and `JWT_KID` SHALL be required with no default; a missing or empty value SHALL make `Load` return an error that names the variable. The service SHALL declare no `*_ENABLED` variable other than `OTEL_ENABLED`, `GRPC_REFLECTION_ENABLED` and `SEED_ADMIN_ENABLED`, SHALL NOT declare `DATABASE_ENABLED`, `KAFKA_ENABLED`, `OUTBOX_ENABLED`, `OUTBOX_MAX_ATTEMPTS`, `OUTBOX_CLAIM_LOCK_SECONDS`, `SESSION_SWEEP_ENABLED`, `UPSTREAM_CALL_TIMEOUT_SECONDS`, `SHUTDOWN_GRACE_SECONDS` or `MOCK_DATA`, and SHALL ignore their values when set. `.env.example` SHALL list exactly the declared keys.

#### Scenario: Load reads the environment
- **WHEN** `ENV=local`, `GRPC_PORT=51053`, `DATABASE_URL=postgres://x/y`, `UPSTREAM_AUDIT_ADDR=audit:50061`, a valid `JWT_PRIVATE_KEY` and `JWT_KID=k1` are set
- **THEN** `Load` returns `GRPC.Port` 51053, `Postgres.URL` `postgres://x/y`, `Postgres.MaxConns` 10, `OTel.Enabled` false, `JWT.TTLSeconds` 3600, `JWKS` port 50063, `Kafka.Brokers` `localhost:9092`, `Audit.Addr` the given `UPSTREAM_AUDIT_ADDR` and `Outbox` purge retention 168 h every 1 h
- **VERIFIED BY**: `identity` `internal/config` `TestLoadReadsEnvironment`

#### Scenario: A missing database URL fails the load
- **WHEN** every required variable except `DATABASE_URL` is set
- **THEN** `Load` returns an error whose text contains `DATABASE_URL`
- **VERIFIED BY**: `identity` `internal/config` `TestLoadRequiresDatabaseURL`

#### Scenario: A missing port, environment, key or key id fails the load
- **WHEN** `Load` runs four times, each with one of `GRPC_PORT`, `ENV`, `JWT_PRIVATE_KEY` and `JWT_KID` empty
- **THEN** each call returns an error naming that variable
- **VERIFIED BY**: `identity` `internal/config` `TestValidateRequiresPrivateKeyAndKID`

#### Scenario: No dependency enable flag is declared
- **WHEN** the declared environment keys of `Settings` are listed
- **THEN** every key ending in `_ENABLED` is one of `OTEL_ENABLED`, `GRPC_REFLECTION_ENABLED` and `SEED_ADMIN_ENABLED`, and none of the nine removed variable names is present
- **VERIFIED BY**: `identity` `internal/config` `TestNoDependencyEnableFlags`

#### Scenario: Removed variables are ignored when set
- **WHEN** `DATABASE_ENABLED=false`, `KAFKA_ENABLED=false`, `OUTBOX_ENABLED=false` and `SESSION_SWEEP_ENABLED=false` are set with a valid environment
- **THEN** `Load` succeeds and the resulting settings equal those of the same environment without them
- **VERIFIED BY**: `identity` `internal/config` `TestRemovedVariablesAreIgnored`

#### Scenario: The audit address is required in every ENV
- **WHEN** `Load` runs with every other variable valid and `UPSTREAM_AUDIT_ADDR` empty, once with `ENV=local` and once with `ENV=production`
- **THEN** both calls return an error naming `UPSTREAM_AUDIT_ADDR`
- **VERIFIED BY**: `identity` `internal/config` `TestAuditAddrRequiredInEveryEnv`

#### Scenario: Purge settings are validated
- **WHEN** `OUTBOX_PURGE_RETENTION=0s`, and in a second case `OUTBOX_PURGE_INTERVAL=0s`, is loaded
- **THEN** each call returns an error naming the variable
- **VERIFIED BY**: `identity` `internal/config` `TestOutboxPurgeSettingsValidated`

#### Scenario: .env.example matches the declared keys
- **WHEN** `.env.example` is compared with the declared keys
- **THEN** every declared key appears once and no other key appears
- **VERIFIED BY**: `identity` `internal/config` `TestEnvExampleInSync`

## MODIFIED Requirements

### Requirement: The first admin is still seeded only on request

When `SEED_ADMIN_ENABLED=true`, `app.Run` SHALL ensure the admin account on the already migrated database before serving, using `SEED_ADMIN_USERNAME` and `SEED_ADMIN_PASSWORD`, and SHALL log a seeding error as a warning without the password. When it is unset or false it SHALL create no account.

#### Scenario: Default configuration creates no admin
- **WHEN** the migrations have run and `app.Run` starts without `SEED_ADMIN_ENABLED`
- **THEN** the `users` table has 0 rows with role `admin`
- **VERIFIED BY**: `identity` `internal/app` `TestRunSeedsNoAdminByDefault`

#### Scenario: Enabled seeding creates the admin once
- **WHEN** `app.Run` starts twice with `SEED_ADMIN_ENABLED=true` and a 12-character password
- **THEN** exactly one admin user exists and `Login` with those credentials returns an `admin` scope
- **VERIFIED BY**: `identity` `internal/app` `TestRunSeedsAdminOnce`

## REMOVED Requirements

### Requirement: The database is always on and migrations run only through the migrate subcommand

**Reason**: The service no longer holds or applies its migrations.
**Migration**: "The database is always on and identity never migrates" keeps what is still true; the runner and the roles are in `go-root-module`.

### Requirement: Settings come from the environment without dependency flags

**Reason**: The service no longer holds or applies its migrations.
**Migration**: "identity loads its settings from the environment without dependency flags" keeps what is still true; the runner and the roles are in `go-root-module`.
