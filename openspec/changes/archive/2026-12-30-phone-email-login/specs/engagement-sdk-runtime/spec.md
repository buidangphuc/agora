## MODIFIED Requirements

### Requirement: Settings come from the SDK groups, name every variable and refuse an unrecognised ENV

`engagement` SHALL load its settings with `config.Load` of go-sdk from the groups `Runtime`, `GRPC`, `Postgres`, `OTel`, `Kafka`, `Outbox`, `Audit`, `LogKeyFP` and the service groups `Events` (`KAFKA_CONSUMER_GROUP`, `KAFKA_LISTING_TOPIC`, `ENGAGEMENT_EVENTS_TOPIC`), `Upstream` (`UPSTREAM_ORDER_ADDR`, `UPSTREAM_AUDIT_ADDR`, `UPSTREAM_IDENTITY_ADDR`) and `Reports` (`REPORT_RETENTION_DAYS`, `REPORT_SWEEP_INTERVAL`). `ENV`, `GRPC_PORT` (positive, no SDK default), `DATABASE_URL`, `UPSTREAM_ORDER_ADDR`, `UPSTREAM_AUDIT_ADDR` and `UPSTREAM_IDENTITY_ADDR` SHALL be required in every `ENV`: every upstream the service calls has a required address and there is no mode without it; the SDK `Audit` group alone would accept an empty address in `local` and `test`, so the service SHALL add its own check after the SDK groups. The service image and `.env.example` SHALL keep supplying `GRPC_PORT=50054`. The service SHALL NOT declare `DATABASE_ENABLED`, `KAFKA_ENABLED`, `ENGAGEMENT_OUTBOX_RELAY_INTERVAL`, `SHUTDOWN_GRACE_SECONDS` or `UPSTREAM_CALL_TIMEOUT_SECONDS`: every call to `order` and `audit` is bounded by the SDK's fixed 2 s. `Load` SHALL refuse `GRPC_REFLECTION_ENABLED=true` whenever `ENV` is anything other than `local` or `test`. An `ENV` outside `local`, `test`, `staging`, `stage`, `prod` and `production` (the four strict names matched case-insensitively), for example `dev`, SHALL fail `Load` with an error that names `ENV`, whatever the other settings are. When `ENV` is staging, stage, prod or production (case-insensitive), `Load` SHALL also refuse an empty `KAFKA_BROKERS` or `LOG_KEY_FP_SECRET`. `.env.example` SHALL list exactly the declared variables.

#### Scenario: Engagement SDK: Missing ENV is refused
- **WHEN** `Load` runs with `ENV` unset and `GRPC_PORT=50054`, `DATABASE_URL`, the three upstream addresses set
- **THEN** it returns an error that names `ENV`
- **VERIFIED BY**: `engagement` `internal/config` `TestLoadRefusesMissingEnv`

#### Scenario: Engagement SDK: Empty database url is refused in every ENV
- **WHEN** `Load` runs with `ENV=local`, `GRPC_PORT=50054`, the three upstream addresses set and an empty `DATABASE_URL`
- **THEN** it returns an error that names `DATABASE_URL`
- **VERIFIED BY**: `engagement` `internal/config` `TestLoadRefusesEmptyDatabaseURL`

#### Scenario: Engagement SDK: Empty order address is refused in every ENV
- **WHEN** `Load` runs with `ENV=local`, `GRPC_PORT=50054`, `DATABASE_URL` and `UPSTREAM_AUDIT_ADDR` set and an empty `UPSTREAM_ORDER_ADDR`
- **THEN** it returns an error that names `UPSTREAM_ORDER_ADDR`
- **VERIFIED BY**: `engagement` `internal/config` `TestLoadRefusesEmptyOrderAddr`

#### Scenario: Engagement SDK: Empty audit address is refused in every ENV
- **WHEN** `Load` runs with otherwise valid settings and an empty `UPSTREAM_AUDIT_ADDR`, once with `ENV=local` and once with `ENV=test`
- **THEN** each call returns an error that names `UPSTREAM_AUDIT_ADDR`
- **VERIFIED BY**: `engagement` `internal/config` `TestLoadRefusesEmptyAuditAddr`

#### Scenario: Engagement SDK: Missing port is refused
- **WHEN** `Load` runs with `ENV=local`, `DATABASE_URL`, the three upstream addresses set and `GRPC_PORT` unset, and then with `GRPC_PORT=` empty
- **THEN** both calls return an error that names `GRPC_PORT`
- **VERIFIED BY**: `engagement` `internal/config` `TestLoadRefusesMissingGRPCPort`

#### Scenario: Engagement SDK: Removed switches are not declared and have no effect
- **WHEN** `Load` runs with valid settings including `GRPC_PORT=50054` and also `DATABASE_ENABLED=false`, `KAFKA_ENABLED=false`, `ENGAGEMENT_OUTBOX_RELAY_INTERVAL=1h` and `UPSTREAM_CALL_TIMEOUT_SECONDS=30`
- **THEN** it succeeds with the database still required, `DeclaredEnvKeys` contains none of the five removed names, and the outbox poll interval is the `OUTBOX_POLL_INTERVAL` default of 1 s
- **VERIFIED BY**: `engagement` `internal/config` `TestRemovedSwitchesAreNotDeclared`

#### Scenario: Engagement SDK: Strict ENV refuses reflection
- **WHEN** `Load` runs with otherwise valid settings and `GRPC_REFLECTION_ENABLED=true`, once with `ENV=staging` and once with `ENV=prod`
- **THEN** each call returns an error that names `GRPC_REFLECTION_ENABLED`
- **VERIFIED BY**: `engagement` `internal/config` `TestStrictEnvRefusesReflection`

#### Scenario: Engagement SDK: Unrecognised ENV fails at load
- **WHEN** `Load` runs with otherwise valid settings and `ENV=dev`, once with `GRPC_REFLECTION_ENABLED=true` and once with `GRPC_REFLECTION_ENABLED=false`
- **THEN** each call returns an error that names `ENV`
- **VERIFIED BY**: `engagement` `internal/config` `TestUnrecognisedEnvFailsAtLoad`

#### Scenario: Engagement SDK: Local and test ENV allow reflection
- **WHEN** `Load` runs with `GRPC_REFLECTION_ENABLED=true` and `ENV=local`, and then with `ENV=test`
- **THEN** both calls succeed with reflection true
- **VERIFIED BY**: `engagement` `internal/config` `TestLocalAndTestAllowReflection`

#### Scenario: Engagement SDK: Strict ENV requires brokers, audit address and fingerprint secret
- **WHEN** `Load` runs with `ENV=prod`, `GRPC_PORT=50054`, `DATABASE_URL` and `UPSTREAM_ORDER_ADDR` set and `KAFKA_BROKERS`, `UPSTREAM_AUDIT_ADDR` and `LOG_KEY_FP_SECRET` all empty
- **THEN** it returns one error that names all three variables (the audit address is refused in every `ENV`, brokers and secret only in a strict one)
- **VERIFIED BY**: `engagement` `internal/config` `TestStrictEnvRequiresBrokersAuditAndSecret`

#### Scenario: Engagement SDK: Local defaults
- **WHEN** `Load` runs with `ENV=local`, `GRPC_PORT=50054`, a `DATABASE_URL`, and the three upstream addresses only
- **THEN** it succeeds, `GRPC_PORT` is 50054, reflection is false, the listing topic is `listing.events`, the consumer group is `engagement.feed`, the events topic is `engagement.events` and `REPORT_RETENTION_DAYS` is 730
- **VERIFIED BY**: `engagement` `internal/config` `TestLoadLocalDefaults`

#### Scenario: Engagement SDK: Example file matches the declared variables
- **WHEN** `.env.example` and the declared variables of the settings are compared in both directions
- **THEN** no variable is missing on either side
- **VERIFIED BY**: `engagement` `internal/config` `TestEnvExampleInSync`
