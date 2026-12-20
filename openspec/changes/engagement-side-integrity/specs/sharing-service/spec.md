## MODIFIED Requirements

### Requirement: Share links are created and resolved with unchanged behaviour

`platform.sharing.v1.SharingService` SHALL keep serving `CreateShareLink` and `ResolveShareLink` on the configured gRPC port (50065 in compose) after the move to the SDK. `CreateShareLink(target_type, target_id, utm)` SHALL return `InvalidArgument` when `target_type` or `target_id` is empty, when `target_type` is not exactly one of `listing`, `shop`, `seller`, `referral`, when `target_id` has more than 128 runes, or when `utm` has more than 10 keys, a key longer than 32 runes or a value longer than 128 runes (validation runs before any store access and the error message names the field, never the value), SHALL mint a 7-character base62 `short_code` with `crypto/rand`, SHALL retry up to 5 times on a code collision, and SHALL accept anonymous callers. `ResolveShareLink(short_code)` SHALL return `InvalidArgument` on an empty code and `NotFound` on an unknown code, and SHALL otherwise atomically increment `click_count` and return the target, `utm`, `og_meta` and the post-increment `click_count`. An error that is not a domain error SHALL reach the caller as `Internal` with message `internal error` and no cause. These behaviours SHALL be implemented in `internal/sharelink` (no grpc import) behind `internal/rpc`, over `internal/store`.

#### Scenario: A created share link resolves back to its target
- **WHEN** `CreateShareLink` is called with target `listing` / `listing_001` and then `ResolveShareLink` is called with the returned code
- **THEN** the resolve response carries target `listing` / `listing_001` and the OG meta defaults, and `click_count` is 1
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/services/new_services.feature` `A created share link resolves back to its target with OG meta`

#### Scenario: Handler round trip returns the stored link
- **WHEN** the `rpc` handler creates a link for `listing` / `abc` and resolves the returned code
- **THEN** the resolved target equals the created target and the code has 7 base62 characters
- **VERIFIED BY**: `team-sharing/internal/rpc` `TestHandlerCreateThenResolve`

#### Scenario: Unknown short code is NotFound
- **WHEN** `ResolveShareLink` is called with a well-formed code that was never created
- **THEN** the call fails with code `NotFound`
- **VERIFIED BY**: `team-sharing/internal/rpc` `TestHandlerResolveUnknownIsNotFound`

#### Scenario: Empty target or empty code is InvalidArgument
- **WHEN** `CreateShareLink` is called with an empty `target_type`, then with an empty `target_id`, and `ResolveShareLink` is called with an empty code
- **THEN** each of the three calls fails with code `InvalidArgument`
- **VERIFIED BY**: `team-sharing/internal/rpc` `TestHandlerCreateInvalidArgument`
- **VERIFIED BY**: `team-sharing/internal/rpc` `TestMapErrDomainTable`

#### Scenario: Each resolve increments click_count by exactly one
- **WHEN** a created link is resolved 3 times
- **THEN** the three responses carry `click_count` 1, 2 and 3
- **VERIFIED BY**: `team-sharing/internal/sharelink` `TestResolveIncrementsClickCount`

#### Scenario: A target type outside the allow-list is refused
- **WHEN** `CreateShareLink` is called with `target_type` `evil`, then `Listing`, then `listing ` (trailing space)
- **THEN** each call returns `InvalidArgument` naming `target_type`, and no row is stored
- **VERIFIED BY**: `team-sharing/internal/sharelink` `TestCreateRejectsTargetTypeOutsideAllowList`

#### Scenario: Each allowed target type is accepted
- **WHEN** `CreateShareLink` is called once with each of `listing`, `shop`, `seller` and `referral`
- **THEN** all four calls succeed and each resolves to its own target type
- **VERIFIED BY**: `team-sharing/internal/sharelink` `TestCreateAcceptsEveryAllowedTargetType`

#### Scenario: A target id is capped at 128 runes
- **WHEN** `CreateShareLink` is called with a `target_id` of 128 runes, then of 129 runes
- **THEN** the first succeeds and the second returns `InvalidArgument` naming `target_id`, and the second stores no row
- **VERIFIED BY**: `team-sharing/internal/sharelink` `TestCreateTargetIDCapBoundary`

#### Scenario: The UTM map is bounded
- **WHEN** `CreateShareLink` is called with 10 utm keys, with 11, with a 33-rune key and with a 129-rune value
- **THEN** the first succeeds and the other three return `InvalidArgument` naming `utm`, and the error text does not contain the key or value
- **VERIFIED BY**: `team-sharing/internal/sharelink` `TestCreateUTMBounds`

#### Scenario: A nil UTM map is stored as an empty object
- **WHEN** `CreateShareLink` is called with no UTM and the link is resolved
- **THEN** the resolved `utm` is empty and the call succeeds
- **VERIFIED BY**: `team-sharing/internal/sharelink` `TestCreateWithNilUTM`

#### Scenario: Mint retries on collision and then gives up
- **WHEN** the store reports a code collision on each of 5 consecutive attempts
- **THEN** `CreateShareLink` fails after exactly 5 store attempts with a non-domain error that reaches the caller as `Internal` `internal error`
- **VERIFIED BY**: `team-sharing/internal/sharelink` `TestCreateGivesUpAfterFiveCollisions`

#### Scenario: A non-domain error hides its cause
- **WHEN** the store returns `errors.New("dial tcp 10.0.0.9: refused")` during a resolve
- **THEN** the caller receives code `Internal`, message `internal error`, and the message does not contain `10.0.0.9`
- **VERIFIED BY**: `team-sharing/internal/rpc` `TestMapErrHidesInternalCause`

### Requirement: Settings are the SDK groups and `.env.example` matches them

`internal/config.Settings` SHALL embed `config.Runtime` and `config.GRPC` and hold `Postgres config.Postgres`, `Kafka config.Kafka`, `OTel config.OTel` and an `Events` group, and `Load` SHALL be `config.Load[Settings]()`. It SHALL read exactly these variables: `ENV` (required, no default), `LOG_LEVEL` (`info`), `LOG_JSON` (`true`), `GRPC_HOST` (`0.0.0.0`), `GRPC_PORT` (required), `SHUTDOWN_GRACE` (`10s`), `SHUTDOWN_DRAIN_DELAY` (`0s`), `GRPC_REFLECTION_ENABLED` (`false`), `DATABASE_URL` (required), `DB_MAX_CONNS` (`10`), `KAFKA_BROKERS` (SDK default `localhost:9092` in a local ENV, required in staging and prod), `IDENTITY_EVENTS_TOPIC` (`identity.events`), `KAFKA_ERASURE_CONSUMER_GROUP` (`team-sharing-erasure`), `LOG_KEY_FP_SECRET` (optional), `OTEL_ENABLED` (`false`), `OTEL_EXPORTER_OTLP_ENDPOINT` and `OTEL_SERVICE_NAME`. `team-sharing/.env.example` SHALL declare exactly those variables and no others, and SHALL NOT contain `DATABASE_ENABLED` or `SHUTDOWN_GRACE_SECONDS`. gRPC reflection SHALL be off unless `GRPC_REFLECTION_ENABLED=true`, and `config.Load` SHALL refuse `true` when `Runtime.IsStrict()`.

#### Scenario: Valid settings load with the documented defaults
- **WHEN** `config.Load` runs with `ENV=local`, `GRPC_PORT=50099` and a `DATABASE_URL`
- **THEN** `Port` is 50099, `Postgres.URL` equals the given URL, `MaxConns` is 10, `ShutdownGrace` is 10s and `LogLevel` is `info`
- **VERIFIED BY**: `team-sharing/internal/config` `TestConfigLoad`

#### Scenario: Missing ENV or GRPC_PORT is refused
- **WHEN** `config.Load` runs with a valid `DATABASE_URL` and an empty `ENV`, then with `ENV=local` and an empty `GRPC_PORT`
- **THEN** the first error names `ENV` and the second names `GRPC_PORT`
- **VERIFIED BY**: `team-sharing/internal/config` `TestConfigLoadRequiresEnvAndPort`

#### Scenario: A malformed duration is refused
- **WHEN** `config.Load` runs with `SHUTDOWN_GRACE=ten`
- **THEN** it returns an error that names `SHUTDOWN_GRACE`
- **VERIFIED BY**: `team-sharing/internal/config` `TestConfigLoadRejectsBadDuration`

#### Scenario: `.env.example` is in sync with Settings
- **WHEN** `.env.example` and `config.Settings` are compared by `CheckEnvExample`
- **THEN** the two sets of variable names are equal and `DATABASE_ENABLED` and `SHUTDOWN_GRACE_SECONDS` are absent
- **VERIFIED BY**: `team-sharing/internal/config` `TestEnvExampleInSync`

## ADDED Requirements

### Requirement: UserErased blanks the creator of the user's share links

On `identity.events/UserErased` team-sharing SHALL set `share_links.created_by` to the empty string for every link whose `created_by` equals the event's `user_id`, in one statement keyed only by that id. It SHALL keep every link row, its `short_code`, target, `utm`, `og_meta` and `click_count`, so shared URLs keep resolving, SHALL NOT change links of other users or anonymous links, and SHALL be idempotent: a replay changes nothing and needs no dedupe table. No log record SHALL carry the raw user id.

#### Scenario: The creator is blanked and the link keeps working
- **WHEN** user U created 3 links, user W created 1, and a `UserErased` for U is consumed
- **THEN** the 3 links of U have `created_by` `''` and still resolve with their original targets and `click_count`, and the link of W keeps `created_by` `W`
- **VERIFIED BY**: `team-sharing/internal/store` `TestBlankCreatorKeepsLinksAndOthers` (Postgres)

#### Scenario: A user with no links is a no-op
- **WHEN** a `UserErased` event for a user with no links is consumed
- **THEN** the handler completes OK and no row changes
- **VERIFIED BY**: `team-sharing/internal/events` `TestErasureUnknownUserIsNoOp`

#### Scenario: A replayed event changes nothing
- **WHEN** the same `UserErased` is applied twice
- **THEN** the second application reports 0 rows changed and the table equals its state after the first
- **VERIFIED BY**: `team-sharing/internal/events` `TestErasureReplayIsIdempotent`

#### Scenario: A store failure is retried
- **WHEN** the database fails during the blank statement
- **THEN** the record is not committed, `created_by` is unchanged, and the redelivery blanks it after recovery
- **VERIFIED BY**: `team-sharing/internal/events` `TestErasureStoreFailureIsRetried`

#### Scenario: Anonymous links are never matched
- **WHEN** a `UserErased` with user id `anonymous` is consumed over links whose `created_by` is `''`
- **THEN** no row changes
- **VERIFIED BY**: `team-sharing/internal/events` `TestErasureNeverTouchesAnonymousLinks`

### Requirement: team-sharing consumes identity events with its own group and DLQ

team-sharing SHALL consume `identity.events` (`IDENTITY_EVENTS_TOPIC`) in the group `KAFKA_ERASURE_CONSUMER_GROUP` and act only on envelopes of type `platform.identity.v1.UserErased`. An undecodable envelope or a `UserErased` with an empty `user_id` SHALL be published to the DLQ topic `identity.events.sharing.dlq` without retry and then committed past; envelopes of any other type SHALL be skipped without a DLQ record. Offsets SHALL be committed only after the blank statement committed. Kafka SHALL be required: the service SHALL NOT boot without brokers in a strict ENV, and readiness SHALL stay Postgres only. Logged record keys SHALL be fingerprints keyed by `LOG_KEY_FP_SECRET`, never the raw user id.

#### Scenario: Poison records go to the DLQ
- **WHEN** a record that is not a valid `EventEnvelope`, and a `UserErased` with an empty `user_id`, are produced
- **THEN** each is published to `identity.events.sharing.dlq`, no row changes and the offset advances past both
- **VERIFIED BY**: `team-sharing/internal/events` `TestErasureMalformedEventIsPermanent`

#### Scenario: Other event types are ignored
- **WHEN** a `UserStatusChanged` envelope is produced to `identity.events`
- **THEN** no row changes, the DLQ receives no record and the offset advances
- **VERIFIED BY**: `team-sharing/internal/events` `TestErasureIgnoresOtherEventTypes`

#### Scenario: The erased id is not logged
- **WHEN** a `UserErased` for U is consumed and one store call fails
- **THEN** the captured log output does not contain U's id
- **VERIFIED BY**: `team-sharing/internal/events` `TestErasureLogsNoRawUserID`

#### Scenario: A Kafka outage keeps the service ready
- **WHEN** the broker is unreachable and `ResolveShareLink` is called
- **THEN** the call succeeds and the overall health status stays SERVING
- **VERIFIED BY**: `team-sharing/internal/app` `TestKafkaOutageKeepsReadiness`

#### Scenario: A strict ENV without brokers refuses to load
- **WHEN** settings load with `ENV=prod` and `KAFKA_BROKERS` unset
- **THEN** `Load` returns an error naming `KAFKA_BROKERS`
- **VERIFIED BY**: `team-sharing/internal/config` `TestStrictEnvRequiresKafkaBrokers`
