## REMOVED Requirements

### Requirement: Unsafe configuration is refused in staging and production

**Reason**: The setting `PASSWORD_RESET_EXPOSE_TOKEN` is gone. The other refusals are unchanged.

**Migration**: Replaced by "A strict environment refuses unsafe settings" in this capability.

## ADDED Requirements

### Requirement: A strict environment refuses unsafe settings

When `Runtime.IsStrict()` (ENV `staging`, `stage`, `prod`, `production`, any case), `config.Load` SHALL refuse `GRPC_REFLECTION_ENABLED=true`, an empty `KAFKA_BROKERS` and an empty `LOG_KEY_FP_SECRET`, each with an error naming the variable, SHALL refuse in the same call `JWT_KID` `dev-2026` and the committed development signing key (matched by public-key fingerprint, whatever the kid) with an error whose text contains `refusing to start` and names `JWT_KID` or `JWT_PRIVATE_KEY`, SHALL report every refusal of one load together instead of stopping at the first, and the reflection refusal SHALL come from the resolve step that runs before any group validation. `app.Run` SHALL repeat the signing-key refusal, with the same text, before it opens any connection. When `ENV` is `local` or `test` the same values SHALL be accepted, `KAFKA_BROKERS` SHALL default to `localhost:9092`. `GRPC_REFLECTION_ENABLED` SHALL default to false.

#### Scenario: Strict ENV refuses reflection before validation
- **WHEN** `ENV=production`, `GRPC_REFLECTION_ENABLED=true` and `DATABASE_URL` is missing
- **THEN** `Load` returns the reflection refusal and not the `DATABASE_URL` error
- **VERIFIED BY**: `identity` `internal/config` `TestStrictEnvRefusesReflectionBeforeValidation`

#### Scenario: Reflection is off by default and accepted locally
- **WHEN** `ENV=local` is loaded once without `GRPC_REFLECTION_ENABLED` and once with it set to true
- **THEN** the first load has `ReflectionEnabled` false and the second has it true
- **VERIFIED BY**: `identity` `internal/config` `TestReflectionDefaultsOffAndLocalAccepts`

#### Scenario: Strict ENV requires the brokers and log fingerprint secret
- **WHEN** `ENV` is `staging` and, in turn, `KAFKA_BROKERS` and `LOG_KEY_FP_SECRET` are empty with every other variable valid
- **THEN** each `Load` returns an error naming the empty variable, and the same two cases with `ENV=local` succeed
- **VERIFIED BY**: `identity` `internal/config` `TestStrictEnvRequiresDependencyAddresses`

#### Scenario: The development signing key is refused when settings load in a deployed ENV
- **WHEN** `ENV=production` is loaded with `JWT_KID=dev-2026`, and in a second case with the committed development key under another kid, in both cases with `LOG_KEY_FP_SECRET` empty
- **THEN** each `Load` returns one error whose text contains `refusing to start` and names `JWT_KID` or `JWT_PRIVATE_KEY` and also names `LOG_KEY_FP_SECRET`, and contains no key material
- **VERIFIED BY**: `identity` `internal/config` `TestStrictEnvRefusesDevSigningKey`

#### Scenario: Every strict refusal of one load is reported together
- **WHEN** `ENV=staging` is loaded with `GRPC_REFLECTION_ENABLED=true`, the development key, and empty `KAFKA_BROKERS` and `LOG_KEY_FP_SECRET`
- **THEN** the single returned error names all four causes
- **VERIFIED BY**: `identity` `internal/config` `TestStrictEnvReportsAllRefusals`

#### Scenario: The development signing key is refused by Run in a deployed ENV
- **WHEN** `app.Run` starts with `ENV=production` and, in turn, `JWT_KID=dev-2026` with a fresh key, and the committed development key under another kid
- **THEN** each call returns an error whose text contains `refusing to start` and names `JWT_KID` or `JWT_PRIVATE_KEY` before any database connection is attempted, and the error text contains no key material
- **VERIFIED BY**: `identity` `internal/app` `TestRunRefusesDevSigningKeyBeforeConnecting`

#### Scenario: An unusable signing key fails boot in every ENV
- **WHEN** `app.Run` starts with `ENV=local` and `JWT_PRIVATE_KEY` that is not a PEM RSA key
- **THEN** it returns an error before connecting and nothing listens
- **VERIFIED BY**: `identity` `internal/app` `TestRunFailsOnUnparsableSigningKey`

#### Scenario: Seed admin keeps its guard
- **WHEN** `SEED_ADMIN_ENABLED=true` is loaded with `SEED_ADMIN_PASSWORD` empty, with 11 characters, with 12 characters, and `SEED_ADMIN_ENABLED` is unset
- **THEN** the first two loads return an error naming `SEED_ADMIN_PASSWORD`, the third succeeds, and the fourth succeeds with seeding off
- **VERIFIED BY**: `identity` `internal/config` `TestSeedAdminValidation`

## MODIFIED Requirements

### Requirement: Settings come from the environment without dependency flags

`config.Load` SHALL read the SDK groups `Runtime`, `GRPC`, `Postgres`, `OTel`, `Kafka`, `Outbox`, `Audit` and `LogKeyFP` and the service groups for `IDENTITY_EVENTS_TOPIC`, the JWT and JWKS settings, `SEED_ADMIN_*`, the retention durations and the outbox purge (`OUTBOX_PURGE_RETENTION`, `OUTBOX_PURGE_INTERVAL`). `UPSTREAM_AUDIT_ADDR` SHALL be required in every ENV (the audit client is an upstream the service uses; no fallback mode). A migrate-only loader (`config.LoadMigrate`: `ENV` and `DATABASE_URL`) SHALL serve the `migrate up` subcommand. `ENV`, `GRPC_PORT`, `DATABASE_URL`, `JWT_PRIVATE_KEY` and `JWT_KID` SHALL be required with no default; a missing or empty value SHALL make `Load` return an error that names the variable. The service SHALL declare no `*_ENABLED` variable other than `OTEL_ENABLED`, `GRPC_REFLECTION_ENABLED` and `SEED_ADMIN_ENABLED`, SHALL NOT declare `DATABASE_ENABLED`, `KAFKA_ENABLED`, `OUTBOX_ENABLED`, `OUTBOX_MAX_ATTEMPTS`, `OUTBOX_CLAIM_LOCK_SECONDS`, `SESSION_SWEEP_ENABLED`, `UPSTREAM_CALL_TIMEOUT_SECONDS`, `SHUTDOWN_GRACE_SECONDS` or `MOCK_DATA`, and SHALL ignore their values when set. `.env.example` SHALL list exactly the declared keys.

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

#### Scenario: The migrate loader needs only the environment and the database
- **WHEN** `LoadMigrate` runs with only `ENV=local` and `DATABASE_URL` set, and again with `DATABASE_URL` empty
- **THEN** the first returns `Postgres.URL` and no error, and the second returns an error naming `DATABASE_URL`
- **VERIFIED BY**: `identity` `internal/config` `TestLoadMigrateNeedsOnlyDatabase`

#### Scenario: .env.example matches the declared keys
- **WHEN** `.env.example` is compared with the declared keys
- **THEN** every declared key appears once and no other key appears
- **VERIFIED BY**: `identity` `internal/config` `TestEnvExampleInSync`
