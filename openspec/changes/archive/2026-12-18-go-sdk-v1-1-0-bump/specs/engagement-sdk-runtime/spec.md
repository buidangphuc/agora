## REMOVED Requirements

### Requirement: Settings come from the SDK groups and name every variable
**Reason**: An unrecognised `ENV` now fails at load (go-sdk v1.1.0 `config.Runtime.Validate`), and the scenario "Unrecognised ENV refuses reflection but is not strict" cannot be renamed in place.
**Migration**: The rules live in the same capability under requirement "Settings come from the SDK groups, name every variable and refuse an unrecognised ENV".

### Requirement: The listing.events consumer runs on the SDK consumer
**Reason**: The consumer no longer retries a record up to 5 attempts; it retries by a 25 s budget (go-sdk v1.1.0), and the scenario title that names the attempt count cannot be renamed in place.
**Migration**: The rules live in the same capability under requirement "The listing.events consumer runs on the SDK consumer with a retry budget".

## ADDED Requirements

### Requirement: Settings come from the SDK groups, name every variable and refuse an unrecognised ENV

team-engagement SHALL load its settings with `config.Load` of go-sdk from the groups `Runtime`, `GRPC`, `Postgres`, `OTel`, `Kafka`, `Outbox`, `Audit`, `LogKeyFP` and the service groups `Events` (`KAFKA_CONSUMER_GROUP`, `KAFKA_LISTING_TOPIC`, `ENGAGEMENT_EVENTS_TOPIC`), `Upstream` (`UPSTREAM_ORDER_ADDR`) and `Reports` (`REPORT_RETENTION_DAYS`, `REPORT_SWEEP_INTERVAL`). `ENV`, `GRPC_PORT` (positive, no SDK default), `DATABASE_URL`, `UPSTREAM_ORDER_ADDR` and `UPSTREAM_AUDIT_ADDR` SHALL be required in every `ENV`: every upstream the service calls has a required address and there is no mode without it; the SDK `Audit` group alone would accept an empty address in `local` and `test`, so the service SHALL add its own check after the SDK groups. The service image and `.env.example` SHALL keep supplying `GRPC_PORT=50054`. The service SHALL NOT declare `DATABASE_ENABLED`, `KAFKA_ENABLED`, `ENGAGEMENT_OUTBOX_RELAY_INTERVAL`, `SHUTDOWN_GRACE_SECONDS` or `UPSTREAM_CALL_TIMEOUT_SECONDS`: every call to team-order and team-audit is bounded by the SDK's fixed 2 s. `Load` SHALL refuse `GRPC_REFLECTION_ENABLED=true` whenever `ENV` is anything other than `local` or `test`. An `ENV` outside `local`, `test`, `staging`, `stage`, `prod` and `production` (the four strict names matched case-insensitively), for example `dev`, SHALL fail `Load` with an error that names `ENV`, whatever the other settings are. When `ENV` is staging, stage, prod or production (case-insensitive), `Load` SHALL also refuse an empty `KAFKA_BROKERS` or `LOG_KEY_FP_SECRET`. `.env.example` SHALL list exactly the declared variables.

#### Scenario: Engagement SDK: Missing ENV is refused
- **WHEN** `Load` runs with `ENV` unset and `GRPC_PORT=50054`, `DATABASE_URL`, `UPSTREAM_ORDER_ADDR` and `UPSTREAM_AUDIT_ADDR` set
- **THEN** it returns an error that names `ENV`
- **VERIFIED BY**: team-engagement `internal/config` `TestLoadRefusesMissingEnv`

#### Scenario: Engagement SDK: Empty database url is refused in every ENV
- **WHEN** `Load` runs with `ENV=local`, `GRPC_PORT=50054`, `UPSTREAM_ORDER_ADDR` and `UPSTREAM_AUDIT_ADDR` set and an empty `DATABASE_URL`
- **THEN** it returns an error that names `DATABASE_URL`
- **VERIFIED BY**: team-engagement `internal/config` `TestLoadRefusesEmptyDatabaseURL`

#### Scenario: Engagement SDK: Empty order address is refused in every ENV
- **WHEN** `Load` runs with `ENV=local`, `GRPC_PORT=50054`, `DATABASE_URL` and `UPSTREAM_AUDIT_ADDR` set and an empty `UPSTREAM_ORDER_ADDR`
- **THEN** it returns an error that names `UPSTREAM_ORDER_ADDR`
- **VERIFIED BY**: team-engagement `internal/config` `TestLoadRefusesEmptyOrderAddr`

#### Scenario: Engagement SDK: Empty audit address is refused in every ENV
- **WHEN** `Load` runs with otherwise valid settings and an empty `UPSTREAM_AUDIT_ADDR`, once with `ENV=local` and once with `ENV=test`
- **THEN** each call returns an error that names `UPSTREAM_AUDIT_ADDR`
- **VERIFIED BY**: team-engagement `internal/config` `TestLoadRefusesEmptyAuditAddr`

#### Scenario: Engagement SDK: Missing port is refused
- **WHEN** `Load` runs with `ENV=local`, `DATABASE_URL`, `UPSTREAM_ORDER_ADDR` and `UPSTREAM_AUDIT_ADDR` set and `GRPC_PORT` unset, and then with `GRPC_PORT=` empty
- **THEN** both calls return an error that names `GRPC_PORT`
- **VERIFIED BY**: team-engagement `internal/config` `TestLoadRefusesMissingGRPCPort`

#### Scenario: Engagement SDK: Removed switches are not declared and have no effect
- **WHEN** `Load` runs with valid settings including `GRPC_PORT=50054` and also `DATABASE_ENABLED=false`, `KAFKA_ENABLED=false`, `ENGAGEMENT_OUTBOX_RELAY_INTERVAL=1h` and `UPSTREAM_CALL_TIMEOUT_SECONDS=30`
- **THEN** it succeeds with the database still required, `DeclaredEnvKeys` contains none of the five removed names, and the outbox poll interval is the `OUTBOX_POLL_INTERVAL` default of 1 s
- **VERIFIED BY**: team-engagement `internal/config` `TestRemovedSwitchesAreNotDeclared`

#### Scenario: Engagement SDK: Strict ENV refuses reflection
- **WHEN** `Load` runs with otherwise valid settings and `GRPC_REFLECTION_ENABLED=true`, once with `ENV=staging` and once with `ENV=prod`
- **THEN** each call returns an error that names `GRPC_REFLECTION_ENABLED`
- **VERIFIED BY**: team-engagement `internal/config` `TestStrictEnvRefusesReflection`

#### Scenario: Engagement SDK: Unrecognised ENV fails at load
- **WHEN** `Load` runs with otherwise valid settings and `ENV=dev`, once with `GRPC_REFLECTION_ENABLED=true` and once with `GRPC_REFLECTION_ENABLED=false`
- **THEN** each call returns an error that names `ENV`
- **VERIFIED BY**: team-engagement `internal/config` `TestUnrecognisedEnvFailsAtLoad`

#### Scenario: Engagement SDK: Local and test ENV allow reflection
- **WHEN** `Load` runs with `GRPC_REFLECTION_ENABLED=true` and `ENV=local`, and then with `ENV=test`
- **THEN** both calls succeed with reflection true
- **VERIFIED BY**: team-engagement `internal/config` `TestLocalAndTestAllowReflection`

#### Scenario: Engagement SDK: Strict ENV requires brokers, audit address and fingerprint secret
- **WHEN** `Load` runs with `ENV=prod`, `GRPC_PORT=50054`, `DATABASE_URL` and `UPSTREAM_ORDER_ADDR` set and `KAFKA_BROKERS`, `UPSTREAM_AUDIT_ADDR` and `LOG_KEY_FP_SECRET` all empty
- **THEN** it returns one error that names all three variables (the audit address is refused in every `ENV`, brokers and secret only in a strict one)
- **VERIFIED BY**: team-engagement `internal/config` `TestStrictEnvRequiresBrokersAuditAndSecret`

#### Scenario: Engagement SDK: Local defaults
- **WHEN** `Load` runs with `ENV=local`, `GRPC_PORT=50054`, a `DATABASE_URL`, a `UPSTREAM_ORDER_ADDR` and a `UPSTREAM_AUDIT_ADDR` only
- **THEN** it succeeds, `GRPC_PORT` is 50054, reflection is false, the listing topic is `listing.events`, the consumer group is `team-engagement-feed`, the events topic is `engagement.events` and `REPORT_RETENTION_DAYS` is 730
- **VERIFIED BY**: team-engagement `internal/config` `TestLoadLocalDefaults`

#### Scenario: Engagement SDK: Example file matches the declared variables
- **WHEN** `.env.example` and the declared variables of the settings are compared in both directions
- **THEN** no variable is missing on either side
- **VERIFIED BY**: team-engagement `internal/config` `TestEnvExampleInSync`

### Requirement: The listing.events consumer runs on the SDK consumer with a retry budget

The service SHALL consume `KAFKA_LISTING_TOPIC` with group `KAFKA_CONSUMER_GROUP`, a fresh group starting at the earliest offset, through `consume.NewConsumer` with DLQ topic `<topic>.dlq`, handing each record to the `ListingEventHandler` of the requirement above. The consumer SHALL retry a failing record by a budget of 25 s per record (`RetryBudget`, no `MaxAttempts`) and SHALL poll one record at a time (`MaxPollRecords` 1), so one poll takes at most the budget plus one handler call and stays under the 60 s group rebalance timeout. A record whose bytes cannot be decoded SHALL go to the DLQ after one attempt; any other handler failure SHALL be retried, with at least 2 attempts, until the budget is spent and then go to the DLQ, after which the offset advances. When a record can be neither handled nor parked, the consumer SHALL return an error, the offset SHALL NOT advance and the process SHALL exit non-zero.

#### Scenario: Engagement SDK: Undecodable record is dead-lettered after one attempt
- **WHEN** a record with bytes that are not an `EventEnvelope` is consumed
- **THEN** it is produced to `listing.events.dlq` with its original key and value after exactly 1 handler attempt and the offset advances (a record that decodes but fails the handler, for example one with an empty listing id, takes the retry-budget path of the next scenario)
- **VERIFIED BY**: team-engagement `internal/events` `TestUndecodableRecordGoesStraightToDLQ`

#### Scenario: Engagement SDK: Failing record is parked within the retry budget
- **WHEN** the store fails every call for a valid record and the consumer runs with a retry budget of at most 500 ms
- **THEN** the handler is called at least 2 times for that record, the record is produced to `listing.events.dlq` once the budget is spent, and the offset advances
- **VERIFIED BY**: team-engagement `internal/events` `TestFailingRecordParkedWithinTheRetryBudget`

#### Scenario: Engagement SDK: Unparkable record stops the service
- **WHEN** the handler keeps failing until the retry budget is spent and the DLQ produce also fails
- **THEN** the consumer returns an error, the offset does not advance, and `app.Run` returns that error
- **VERIFIED BY**: team-engagement `internal/app` `TestConsumerFailureStopsService`

#### Scenario: Engagement SDK: A new group backfills from the start
- **WHEN** the topic holds 3 published-listing events and a service with a new consumer group starts
- **THEN** `seller_listings` holds the 3 rows
- **VERIFIED BY**: team-engagement `internal/events` `TestNewGroupBackfillsFromEarliest`
