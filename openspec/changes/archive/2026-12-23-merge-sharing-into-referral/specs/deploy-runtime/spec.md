## MODIFIED Requirements

### Requirement: Compose runs migrations with the service image and carries no removed flag

In `docker-compose.services.yaml`, every `<svc>-migrate` service of a Go service (team-chat, team-verification, team-search, team-audit, team-notification, team-promotion, team-payment, team-engagement, team-domain, team-order, team-identity, team-referral; every binary has `migrate up`) SHALL build and run that service's image with `command: ["migrate","up"]`, `ENV=local`, the service `DATABASE_URL` and `restart: "no"`, and SHALL NOT use the `migrate/migrate` image or mount `./<svc>/migrations`; the service SHALL `depends_on` it with `condition: service_completed_successfully`. Every Go service block, including the team-analytics ga4-relay, SHALL set `ENV=local`, and every one except team-gateway SHALL set `GRPC_REFLECTION_ENABLED=true` (team-gateway serves the public edge, where reflection stays off), and the ga4-relay block SHALL also set `GRPC_PORT=50059`. No Go service block SHALL contain any of the removed keys `DATABASE_ENABLED`, `KAFKA_ENABLED`, `OUTBOX_ENABLED`, `OUTBOX_MAX_ATTEMPTS`, `OUTBOX_CLAIM_LOCK_SECONDS`, `FEATURE_FLAGS_ENABLED`, `FEATURE_FLAGS_EVAL_TIMEOUT_MS`, `IDENTITY_CONSUMER_ENABLED`, `PAYMENT_SETTLEMENT_CONSUMER_ENABLED`, `ENGAGEMENT_OUTBOX_RELAY_INTERVAL`, `MOCK_PAYMENTS`, `EDGE_REFLECTION_ENABLED`, `GA4_EXPORT_SOURCE`, `GA4_RELAY_PROBE_PORT`, `UPSTREAM_CALL_TIMEOUT_SECONDS` or `HTTP_PORT` (team-gateway), and the file SHALL parse with `docker compose config -q`.

#### Scenario: A migrate service runs the service image

- **WHEN** `docker-compose.services.yaml` is parsed and the `team-order-migrate` block is read
- **THEN** its image is `team-order:local`, its command is `migrate` and `up`, its environment is `ENV=local` and the `team-order` `DATABASE_URL`, and it has no volume; the same holds for `team-referral-migrate` (image `team-referral:local`), and no `<svc>-migrate` block uses the `migrate/migrate` image
- **VERIFIED BY**: `scripts/asdlc/tests/test_compose_deploy_go_sdk_v1.py` `test_migrate_services_run_service_image`

#### Scenario: A Go service waits for its migration and no removed key remains

- **WHEN** every Go service block of the parsed compose file is inspected
- **THEN** each database service has `depends_on` its migrate service with `service_completed_successfully`, each block has `ENV=local`, each block except team-gateway has `GRPC_REFLECTION_ENABLED=true` and team-gateway has no `GRPC_REFLECTION_ENABLED`, and none has a removed key
- **VERIFIED BY**: `scripts/asdlc/tests/test_compose_deploy_go_sdk_v1.py` `test_go_services_depend_on_migrate_and_carry_no_removed_key`, `test_go_services_enable_reflection_locally`

#### Scenario: The relay block sets its gRPC port and environment

- **WHEN** the `ga4-relay` block of the parsed compose file is read
- **THEN** it sets `GRPC_PORT=50059`, `ENV=local` and `GRPC_REFLECTION_ENABLED=true`, and sets no `GA4_RELAY_PROBE_PORT`
- **VERIFIED BY**: `scripts/asdlc/tests/test_compose_deploy_go_sdk_v1.py` `test_relay_sets_grpc_port_and_env`

#### Scenario: The gateway listens on GRPC_PORT

- **WHEN** the `team-gateway` block is parsed
- **THEN** it sets `GRPC_PORT=8080` and `ENV=local`, publishes `8080:8080` and sets neither `HTTP_PORT` nor `EDGE_REFLECTION_ENABLED`
- **VERIFIED BY**: `scripts/asdlc/tests/test_compose_deploy_go_sdk_v1.py` `test_gateway_uses_grpc_port`

#### Scenario: The new dead-letter topics are created locally

- **WHEN** the `redpanda-init` command of the compose file is read
- **THEN** it creates `analytics.events.dlq`, `listing.events.analytics.dlq` and `identity.events.dlq`
- **VERIFIED BY**: `scripts/asdlc/tests/test_compose_deploy_go_sdk_v1.py` `test_redpanda_init_creates_new_dlq_topics`

#### Scenario: The compose file parses

- **WHEN** `docker compose -f docker-compose.yaml -f docker-compose.services.yaml config -q` runs
- **THEN** it exits 0, and the command fails the test rather than skipping when the `docker` binary is absent
- **VERIFIED BY**: `scripts/asdlc/tests/test_compose_deploy_go_sdk_v1.py` `test_compose_config_parses`

## ADDED Requirements

### Requirement: team-referral migrates through a migrate up subcommand

The `team-referral` binary SHALL accept the subcommand `migrate up`, which applies the migrations embedded in the binary (SDK `pkg/migrate`) to the database named by `DATABASE_URL`, then exits 0 without starting a server, and exits non-zero with a message naming `DATABASE_URL` or the failing migration when the database is unreachable or a migration fails. Running the server SHALL NOT apply migrations at boot. Its compose `team-referral-migrate` service and its PreSync Job SHALL use the same shape as every other database service (see the two requirements above), so no Go service keeps a golang-migrate image job or a mounted `migrations/` directory.

#### Scenario: team-referral migrate up applies the embedded migrations

- **WHEN** `team-referral migrate up` runs against an empty Postgres database
- **THEN** the process exits 0, the referral tables and `share_links` exist, and a second run exits 0 and changes nothing
- **VERIFIED BY**: `team-referral/internal/app` `TestMigrateUpAppliesEmbeddedMigrations`, `TestMigrateUpIsIdempotent`

#### Scenario: migrate up fails on an unreachable database or an empty DATABASE_URL

- **WHEN** `team-referral migrate up` runs with an empty `DATABASE_URL`, and again with a `DATABASE_URL` naming a database that does not accept a connection within 5 s
- **THEN** both runs exit non-zero within 10 s and name `DATABASE_URL` in the message
- **VERIFIED BY**: `team-referral/internal/app` `TestMigrateUpRefusesEmptyDatabaseURL`, `TestMigrateUpFailsOnUnreachableDatabase`

#### Scenario: Server boot never migrates

- **WHEN** the team-referral server starts against an empty Postgres database with no prior `migrate up`
- **THEN** it creates no table, so the database schema stays empty until `migrate up` runs
- **VERIFIED BY**: `team-referral/internal/app` `TestBootBinaryNeverMigrates`

#### Scenario: The migrate Job and compose job run the service image

- **WHEN** `charts/service` is rendered for team-referral against its baseline, and `docker-compose.services.yaml` is parsed
- **THEN** it renders one PreSync Job with `args` `migrate` and `up`, `migrate.enabled` is `true` in its settings file, and `team-referral-migrate` uses the service image with `command: ["migrate","up"]` and no volume
- **VERIFIED BY**: `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_only_for_database_services`; `scripts/asdlc/tests/test_compose_deploy_go_sdk_v1.py` `test_migrate_services_run_service_image`

## REMOVED Requirements

### Requirement: team-sharing and team-referral migrate through a migrate up subcommand

**Reason**: `team-sharing` is merged into `team-referral` (ADR-0022), so one binary applies the one migration.
**Migration**: "team-referral migrates through a migrate up subcommand" keeps every other scenario. Recreate `referral_db`; `sharing_db` is no longer used.
