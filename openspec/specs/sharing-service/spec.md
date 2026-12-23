# sharing-service Specification

## Purpose
TBD - created by archiving change sharing-go-sdk-v1. Update Purpose after archive.

## Requirements

### Requirement: Share links are created and resolved with unchanged behaviour

`platform.sharing.v1.SharingService` SHALL keep serving `CreateShareLink` and `ResolveShareLink` on the gRPC port of team-referral (50062 in compose), next to `ReferralService`. `CreateShareLink(target_type, target_id, utm)` SHALL return `InvalidArgument` when `target_type` or `target_id` is empty, when `target_type` is not exactly one of `listing`, `shop`, `seller`, `referral`, when `target_id` has more than 128 runes, or when `utm` has more than 10 keys, a key longer than 32 runes or a value longer than 128 runes (validation runs before any store access and the error message names the field, never the value), SHALL mint a 7-character base62 `short_code` with `crypto/rand`, SHALL retry up to 5 times on a code collision, and SHALL accept anonymous callers. `ResolveShareLink(short_code)` SHALL return `InvalidArgument` on an empty code and `NotFound` on an unknown code, and SHALL otherwise atomically increment `click_count` and return the target, `utm`, `og_meta` and the post-increment `click_count`. A cancelled or expired request context SHALL reach the caller as `Canceled` or `DeadlineExceeded` without the cause; any other error that is not a domain error SHALL reach the caller as `Internal` with message `internal error` and no cause. These behaviours SHALL be implemented in `internal/sharelink` (no grpc import) behind `internal/rpc`, over `internal/store`.

#### Scenario: A created share link resolves back to its target
- **WHEN** `CreateShareLink` is called with target `listing` / `listing_001` and then `ResolveShareLink` is called with the returned code
- **THEN** the resolve response carries target `listing` / `listing_001` and the OG meta defaults, and `click_count` is 1
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/services/new_services.feature` `A created share link resolves back to its target with OG meta`

#### Scenario: Handler round trip returns the stored link
- **WHEN** the `rpc` handler creates a link for `listing` / `abc` and resolves the returned code
- **THEN** the resolved target equals the created target and the code has 7 base62 characters
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestSharingHandlerCreateThenResolve_HandlerRoundTrip`

#### Scenario: Unknown short code is NotFound
- **WHEN** `ResolveShareLink` is called with a well-formed code that was never created
- **THEN** the call fails with code `NotFound`
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestSharingHandlerResolveUnknownIsNotFound`

#### Scenario: Empty target or empty code is InvalidArgument
- **WHEN** `CreateShareLink` is called with an empty `target_type`, then with an empty `target_id`, and `ResolveShareLink` is called with an empty code
- **THEN** each of the three calls fails with code `InvalidArgument`
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestSharingHandlerCreateInvalidArgument`
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestSharingErrorTable`

#### Scenario: Each resolve increments click_count by exactly one
- **WHEN** a created link is resolved 3 times
- **THEN** the three responses carry `click_count` 1, 2 and 3
- **VERIFIED BY**: `contexts/growth/referral/internal/sharelink` `TestResolveIncrementsClickCount`

#### Scenario: A target type outside the allow-list is refused
- **WHEN** `CreateShareLink` is called with `target_type` `evil`, then `Listing`, then `listing ` (trailing space)
- **THEN** each call returns `InvalidArgument` naming `target_type`, and no row is stored
- **VERIFIED BY**: `contexts/growth/referral/internal/sharelink` `TestCreateRejectsTargetTypeOutsideAllowList`

#### Scenario: Each allowed target type is accepted
- **WHEN** `CreateShareLink` is called once with each of `listing`, `shop`, `seller` and `referral`
- **THEN** all four calls succeed and each resolves to its own target type
- **VERIFIED BY**: `contexts/growth/referral/internal/sharelink` `TestCreateAcceptsEveryAllowedTargetType`

#### Scenario: A target id is capped at 128 runes
- **WHEN** `CreateShareLink` is called with a `target_id` of 128 runes, then of 129 runes
- **THEN** the first succeeds and the second returns `InvalidArgument` naming `target_id`, and the second stores no row
- **VERIFIED BY**: `contexts/growth/referral/internal/sharelink` `TestCreateTargetIDCapBoundary`

#### Scenario: The UTM map is bounded
- **WHEN** `CreateShareLink` is called with 10 utm keys, with 11, with a 33-rune key and with a 129-rune value
- **THEN** the first succeeds and the other three return `InvalidArgument` naming `utm`, and the error text does not contain the key or value
- **VERIFIED BY**: `contexts/growth/referral/internal/sharelink` `TestCreateUTMBounds`

#### Scenario: A nil UTM map is stored as an empty object
- **WHEN** `CreateShareLink` is called with no UTM and the link is resolved
- **THEN** the resolved `utm` is empty and the call succeeds
- **VERIFIED BY**: `contexts/growth/referral/internal/sharelink` `TestCreateWithNilUTM`

#### Scenario: Mint retries on collision and then gives up
- **WHEN** the store reports a code collision on each of 5 consecutive attempts
- **THEN** `CreateShareLink` fails after exactly 5 store attempts with a non-domain error that reaches the caller as `Internal` `internal error`
- **VERIFIED BY**: `contexts/growth/referral/internal/sharelink` `TestCreateGivesUpAfterFiveCollisions`

#### Scenario: A non-domain error hides its cause
- **WHEN** the store returns `errors.New("dial tcp 10.0.0.9: refused")` during a resolve
- **THEN** the caller receives code `Internal`, message `internal error`, and the message does not contain `10.0.0.9`
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestSharingErrorHidesInternalCause`

### Requirement: The creator is the forwarded principal and anonymous callers are accepted

`CreateShareLink` SHALL store the principal id forwarded in `x-principal-id` as `created_by` when the principal is authenticated, and `''` when the call carries no principal or the gateway's anonymous principal (`x-principal-id=anonymous` or `x-principal-type=anonymous`). Identity SHALL be read only from `x-principal-{id,type,scopes}` metadata, through the SDK `auth` interceptor; the legacy `x-user-id` header SHALL NOT identify anyone. `CreateShareLink` and `ResolveShareLink` SHALL require no scope.

#### Scenario: An authenticated creator is recorded
- **WHEN** `CreateShareLink` is called with `x-principal-id=user-1` and `x-principal-type=user`
- **THEN** the stored link has `created_by = user-1`
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestSharingHandlerCreateAttributesPrincipal`

#### Scenario: Anonymous creator is accepted and stored as empty
- **WHEN** `CreateShareLink` is called with `x-principal-id=anonymous`, and again with no metadata at all
- **THEN** both calls succeed and the stored `created_by` is `''` for each
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestCreateAnonymousStoresEmptyCreator`

#### Scenario: The legacy user id header identifies nobody
- **WHEN** `CreateShareLink` is called with only `x-user-id=user-9` in metadata
- **THEN** the call succeeds and the stored `created_by` is `''`
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestLegacyUserIDHeaderIgnored`

#### Scenario: Resolve needs no principal and no scope
- **WHEN** `ResolveShareLink` is called with no metadata for an existing code
- **THEN** the call succeeds and returns the target
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestResolveRequiresNoPrincipal`

#### Scenario: Scopes and principal type never decide access
- **WHEN** both RPCs are called on the running service without metadata, with the anonymous principal in each of its forms, with a user or service principal with no scope and with unrelated scopes
- **THEN** every call succeeds, and `created_by` is the principal id for an authenticated principal and `''` for every other caller
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestShareLinkAccessPerForwardedPrincipal`

### Requirement: The service always uses Postgres and has no in-memory mode

team-referral SHALL store every share link in Postgres. `config.Load` SHALL return an error naming `DATABASE_URL` when it is unset or empty, in every `ENV` including `local` and `test`, and the service SHALL NOT supply a default DSN. `app.Run` SHALL return an error, without opening the gRPC listener, when the database does not answer a ping within 5 seconds (`postgres.Open`), in every `ENV` including `local`. Non-test code SHALL NOT contain an in-memory share-link repository, a call to `postgres.OpenOrLocal`, or any environment variable that switches the database on or off; `DATABASE_ENABLED` SHALL NOT be read. An in-memory repository SHALL exist only in `_test.go` files or in `internal/store/fake`, which production code does not import.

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
- **WHEN** every non-test `.go` file under `team-referral`, except `internal/store/fake`, is scanned for `InMemory`, `OpenOrLocal` and the string `DATABASE_ENABLED`
- **THEN** no file matches
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestNoInMemoryStoreOrFallbackInProductionSource`

#### Scenario: A running service persists links in Postgres
- **WHEN** a link is created through the service wired to a throwaway Postgres database with the embedded migration applied, and a second service instance on the same database resolves the code
- **THEN** the second instance returns the same target and `click_count` 1
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestPostgresCreateResolveAcrossInstances`

### Requirement: Settings are the SDK groups and `.env.example` matches them

team-referral SHALL serve share links from its one `internal/config.Settings`: `config.Runtime`, `config.GRPC`, `Postgres`, `OTel`, `Kafka`, `Outbox` and the `Referral` group, loaded with `config.Load[Settings]()`. Share links SHALL add no setting of their own except `LOG_KEY_FP_SECRET` (optional), which keys the fingerprints of record keys in logs; `KAFKA_ERASURE_CONSUMER_GROUP` SHALL NOT be read. `ENV`, `GRPC_PORT` and `DATABASE_URL` SHALL be required and SHALL have no default. `contexts/growth/referral/.env.example` SHALL declare exactly the variables of `Settings`, and SHALL NOT contain `DATABASE_ENABLED` or `SHUTDOWN_GRACE_SECONDS`. gRPC reflection SHALL be off unless `GRPC_REFLECTION_ENABLED=true`, and `config.Load` SHALL refuse `true` when `Runtime.IsStrict()`.

#### Scenario: Valid settings load with the documented defaults
- **WHEN** `config.Load` runs with `ENV=local`, `GRPC_PORT=50099` and a `DATABASE_URL`
- **THEN** `Port` is 50099, `Postgres.URL` equals the given URL, `MaxConns` is 10, `ShutdownGrace` is 10s and `LogLevel` is `info`
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestConfigLoad`

#### Scenario: Missing ENV or GRPC_PORT is refused
- **WHEN** `config.Load` runs with a valid `DATABASE_URL` and an empty `ENV`, then with `ENV=local` and an empty `GRPC_PORT`
- **THEN** the first error names `ENV` and the second names `GRPC_PORT`
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestConfigLoadRequiresEnvAndPort`

#### Scenario: A malformed duration is refused
- **WHEN** `config.Load` runs with `SHUTDOWN_GRACE=ten`
- **THEN** it returns an error that names `SHUTDOWN_GRACE`
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestConfigLoadRejectsBadDuration`

#### Scenario: `.env.example` is in sync with Settings
- **WHEN** `.env.example` and `config.Settings` are compared by `CheckEnvExample`
- **THEN** the two sets of variable names are equal and `DATABASE_ENABLED` and `SHUTDOWN_GRACE_SECONDS` are absent
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestEnvExampleInSync`

### Requirement: Health reports the database and boot does not migrate

`app.Run` SHALL register a `postgres` check with `healthx` so that the readiness health service (empty service name) report `SERVING` while the database answers and `NOT_SERVING` within one probe interval after it stops answering, and SERVING again after it returns; the `liveness` health service SHALL stay `SERVING` whatever the database state. `app.Run` SHALL NOT apply migrations: it SHALL NOT create `share_links` or `schema_migrations` in an empty database. On shutdown (SIGINT or SIGTERM, modelled by cancelling the context) the service SHALL report NOT_SERVING, stop the gRPC server within `SHUTDOWN_GRACE`, and close the pool.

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
- **THEN** the table `share_links` does not exist and `schema_migrations` does not exist after boot
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestBootBinaryNeverMigrates`

#### Scenario: Shutdown stops the server within the grace period
- **WHEN** the context passed to `app.Run` is cancelled while no call is in flight
- **THEN** `app.Run` returns nil within `SHUTDOWN_GRACE` and the listener port refuses new connections
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestShutdownWithinGrace`

#### Scenario: Migrations apply cleanly to an empty database
- **WHEN** `migrate.Up` applies the embedded `internal/store/migrations` to an empty throwaway database, and then a link with a creator is stored
- **THEN** the `share_links` table has the columns `short_code`, `target_type`, `target_id`, `utm`, `og_title`, `og_description`, `og_image_url`, `click_count`, `created_at`, `created_by`
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestMigrationsApply`

### Requirement: The service consumes the tagged SDK and the shared build files

`contexts/growth/referral/go.mod` SHALL contain exactly one `require` for `github.com/buidangphuc/agora/platform-core/packages/go-sdk`, at a tagged release version matching `^v\d+\.\d+\.\d+$` (no pseudo-version and no `-` suffix), SHALL pin golangci-lint as a `tool` directive, SHALL NOT contain a `replace` directive, and the repository SHALL NOT contain `contexts/growth/referral/third_party`, `contexts/growth/referral/make` or `contexts/growth/referral/.golangci.yml`. The root `Makefile` SHALL run its gate with `UNIT=contexts/growth/referral` and lint with `packages/go/.golangci.yml`; the service SHALL hold no `Makefile`, `go-service.mk` or `.golangci.yml`. `cmd/server/main.go` SHALL only create the signal context, call `config.Load` and `app.Run`, and exit non-zero on error.

#### Scenario: go.mod requires the tag without replace
- **WHEN** `contexts/growth/referral/go.mod` is parsed
- **THEN** it requires the go-sdk module exactly once, at a version matching `^v\d+\.\d+\.\d+$`, has a golangci-lint `tool` line and has no `replace` directive
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestModuleRequiresSDKTagWithoutReplace`

#### Scenario: No vendored or copied build files
- **WHEN** the paths `third_party`, `Makefile`, `make` and `.golangci.yml` of `team-referral` are looked up
- **THEN** none exists
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestMakefileUsesSharedFiles`

#### Scenario: The image builds from the module cache
- **WHEN** `docker build -t team-referral:local team-referral` runs with the repository `Dockerfile`
- **THEN** the build exits 0
- **VERIFIED BY**: `docker build -t team-referral:local team-referral` (`make docker UNIT=contexts/growth/referral`)

### Requirement: Calls are logged and panics are contained

Every gRPC call to team-referral SHALL pass through the `grpcx` chain: request id, panic recovery, call logging with request id and the keyed principal fingerprint `principal_fp` (never the raw principal id), and the `auth` interceptor. A panic in a handler SHALL reach the caller as `Internal` with message `internal error` and SHALL NOT stop the process. A call log record SHALL NOT contain the `short_code`, `target_id`, `utm` values or `og_*` text.

#### Scenario: A panicking handler returns Internal and the server keeps serving
- **WHEN** the store panics during one `ResolveShareLink` and a second `ResolveShareLink` for a good code follows
- **THEN** the first call fails with `Internal` `internal error` and the second succeeds
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc` `TestSharingPanicIsContained`

#### Scenario: Call logs carry no link data
- **WHEN** `CreateShareLink` is called for `listing` / `listing-8f3a9c` with an `og_title` of `Secret title`, and the log output of the call is read
- **THEN** one record names the method and carries `principal_fp` equal to `logx.PrincipalFP("user-1")` and no `principal_id` key, and no record contains `user-1`, `listing-8f3a9c`, `Secret title` or the returned short code
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestCallLogsCarryNoLinkData`

#### Scenario: An anonymous call is logged without a principal id
- **WHEN** `ResolveShareLink` is called with `x-principal-id=anonymous` and the log output of the call is read
- **THEN** one record names the method and its code, no record carries `principal_id`, a `principal_fp` is absent or the fingerprint of the literal `anonymous`, and the call is not rejected as unauthenticated
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestAnonymousCallIsLoggedAndServed`

### Requirement: Reflection is off by default and refused in strict ENV

gRPC reflection SHALL be registered only when `GRPC_REFLECTION_ENABLED=true`, and `config.Load` SHALL refuse that value when `Runtime.IsStrict()` with an error naming `GRPC_REFLECTION_ENABLED`.

#### Scenario: Reflection is off by default
- **WHEN** a running service is asked to list services through the reflection API with `GRPC_REFLECTION_ENABLED` unset
- **THEN** the call fails with code `Unimplemented`
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestReflectionOffByDefault`

#### Scenario: Reflection works when enabled locally
- **WHEN** the service runs with `ENV=local` and `GRPC_REFLECTION_ENABLED=true` and the reflection API lists services
- **THEN** the list contains `platform.sharing.v1.SharingService`
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestReflectionEnabledLocally`

#### Scenario: Strict ENV refuses reflection
- **WHEN** `config.Load` runs with `ENV=prod`, `GRPC_REFLECTION_ENABLED=true`, `GRPC_PORT=50099` and a `DATABASE_URL`
- **THEN** it returns an error that names `GRPC_REFLECTION_ENABLED`
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestLoadRefusesReflectionInStrictEnv`

### Requirement: Boot needs no telemetry collector

With `OTEL_ENABLED=false` the service SHALL boot and serve without any OTLP collector reachable.

#### Scenario: Boot with telemetry off and no collector
- **WHEN** `app.Run` starts with `OTEL_ENABLED=false`, `OTEL_EXPORTER_OTLP_ENDPOINT` pointing at a closed port and a reachable database
- **THEN** it serves a successful `CreateShareLink` call and returns no error from boot
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestBootWithoutCollectorWhenOTelOff`

### Requirement: UserErased blanks the creator of the user's share links

On `identity.events/UserErased` team-referral SHALL set `share_links.created_by` to the empty string for every link whose `created_by` equals the event's `user_id`, in the same transaction that erases the user's referral rows, keyed only by that id. It SHALL keep every link row, its `short_code`, target, `utm`, `og_meta` and `click_count`, so shared URLs keep resolving, SHALL NOT change links of other users or anonymous links, and SHALL be idempotent: a replay changes nothing. Each applied event SHALL leave one `Info` record with the fingerprint of the user id. No log record SHALL carry the raw user id.

#### Scenario: The creator is blanked and the link keeps working
- **WHEN** user U created 3 links, user W created 1, and a `UserErased` for U is consumed
- **THEN** the 3 links of U have `created_by` `''` and still resolve with their original targets and `click_count`, and the link of W keeps `created_by` `W`
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestEraseUserBlanksTheCreatorAndKeepsTheLinks` (Postgres)

#### Scenario: A user with no links is a no-op
- **WHEN** a `UserErased` event for a user with no links is consumed
- **THEN** the handler completes OK and no row changes
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestEraseUserBlanksTheCreatorAndKeepsTheLinks`

#### Scenario: A replayed event changes nothing
- **WHEN** the same `UserErased` is applied twice
- **THEN** the second application succeeds and the table equals its state after the first
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestEraseUserBlanksTheCreatorAndKeepsTheLinks`

#### Scenario: A store failure is retried
- **WHEN** the database fails during the blank statement
- **THEN** the record is not committed, neither the share links nor the referral rows change, and the redelivery erases both after recovery
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestEraseUserRollsBackBothWhenTheShareLinksFail`

#### Scenario: Anonymous links are never matched
- **WHEN** a `UserErased` with user id `anonymous` is consumed over links whose `created_by` is `''`
- **THEN** no row changes
- **VERIFIED BY**: `contexts/growth/referral/internal/store` `TestEraseUserBlanksTheCreatorAndKeepsTheLinks`

### Requirement: One UserErased consumer serves referrals and share links

team-referral SHALL consume `UserErased` from `identity.events` (`IDENTITY_EVENTS_TOPIC`) in one group, `REFERRAL_ERASURE_CONSUMER_GROUP` (default `team-referral-erasure`), for referral rows and share links together; no other group or topic SHALL exist for share links. An undecodable envelope or a `UserErased` with an empty `user_id` SHALL be published to the DLQ topic `identity.events.referral.dlq` without retry and then committed past; envelopes of any other type SHALL be skipped without a DLQ record. Offsets SHALL be committed only after the erasure transaction committed. Kafka SHALL be required: the service SHALL NOT boot without brokers in a strict ENV, and readiness SHALL stay Postgres only. Logged record keys SHALL be fingerprints, keyed by `LOG_KEY_FP_SECRET` when it is set, never the raw user id.

#### Scenario: One event erases the referral rows and the share link creator
- **WHEN** user U has a referral code, an account row and a share link, and one `UserErased` for U is produced to `identity.events`
- **THEN** the running service deletes the code and the account row and sets `created_by` of the link to `''`, and the rows of user W do not change
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestErasureConsumerWiredOnIdentityTopic`

#### Scenario: Poison records go to the DLQ
- **WHEN** a record that is not a valid `EventEnvelope`, and a `UserErased` with an empty `user_id`, are produced
- **THEN** each is published to `identity.events.referral.dlq`, no row changes and the offset advances past both
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestErasureConsumerParksMalformed`

#### Scenario: Other event types are ignored
- **WHEN** a `UserStatusChanged` envelope is produced to `identity.events`
- **THEN** no row changes, the DLQ receives no record and the offset advances
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestErasureConsumerIgnoresOtherEvents`

#### Scenario: The erased id is not logged
- **WHEN** a `UserErased` for U is consumed and one store call fails
- **THEN** the captured log output does not contain U's id
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer` `TestErasureLogsNoRawUserID`

#### Scenario: A Kafka outage keeps the service ready
- **WHEN** the broker is unreachable and `ResolveShareLink` is called
- **THEN** the call succeeds and the overall health status stays SERVING
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestKafkaOutageKeepsReadiness`

#### Scenario: A strict ENV without brokers refuses to load
- **WHEN** settings load with `ENV=prod` and `KAFKA_BROKERS` unset
- **THEN** `Load` returns an error naming `KAFKA_BROKERS`
- **VERIFIED BY**: `contexts/growth/referral/internal/config` `TestStrictEnvRequiresKafkaBrokers`
