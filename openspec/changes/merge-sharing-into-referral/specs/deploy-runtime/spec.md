## MODIFIED Requirements

### Requirement: gRPC services are health-probed

The shared `charts/service` chart SHALL, when a service declares a `grpcPort`, render Kubernetes native gRPC `readinessProbe`, `livenessProbe` and `startupProbe` against that port, so a gRPC service that is not yet ready is kept out of endpoints, a hung one is restarted, and a slow-starting one is not killed during boot. Every Go service on the platform (team-chat, team-verification, team-search, team-audit, team-notification, team-promotion, team-payment, team-engagement, team-domain, team-gateway, team-order, team-identity, team-referral, and the team-analytics consumer and ga4-relay) SHALL declare `grpcPort` (or the raw-manifest equivalent) and SHALL set `probes.livenessService: liveness`, so the `livenessProbe` names the health service `liveness`, which does not depend on Postgres or any upstream, while the `readinessProbe` and `startupProbe` carry no service name and follow the overall status (readiness is Postgres and required upstream checks only; no probe checks Kafka). Because Kubernetes permits only one probe of each kind per container, `grpcPort` and `healthPath` are mutually exclusive; team-gateway is probed over gRPC on its `GRPC_PORT` (8080) and only HTTP-only services (team-frontend) use `healthPath`.

#### Scenario: gRPC service renders all three probes

- **WHEN** `helm template` renders `charts/service` for a service with `grpcPort` set (team-domain, port 50051) against its baseline values
- **THEN** the Deployment container has a `readinessProbe`, a `livenessProbe` and a `startupProbe`, each a `grpc:` probe on port 50051, and only the `livenessProbe` has `service: liveness`
- **VERIFIED BY**: `platform-e2e` `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_every_go_service_probes_liveness_by_name`

#### Scenario: HTTP service also gets liveness and startup

- **WHEN** `helm template` renders `charts/service` for a service with `healthPath` set (team-frontend)
- **THEN** the container includes an HTTP `readinessProbe` (as today) plus HTTP `livenessProbe` and `startupProbe` on the same path and port
- **VERIFIED BY**: `platform-e2e` `platform-gitops/tests/test_chart_render.py` `test_http_service_ignores_the_liveness_service_value`

#### Scenario: Every Go service renders a liveness probe by name

- **WHEN** `helm template` renders `charts/service` for each of the thirteen chart-based Go services against its baseline values
- **THEN** each Deployment's `livenessProbe.grpc.service` equals `liveness` and each `readinessProbe.grpc` and `startupProbe.grpc` has no `service` key
- **VERIFIED BY**: `platform-e2e` `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_every_go_service_probes_liveness_by_name`; `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_every_go_service_probes_liveness_by_name`

#### Scenario: The gateway renders no HTTP probe

- **WHEN** `helm template` renders `charts/service` for team-gateway against its baseline values
- **THEN** the container has `grpc:` probes on port 8080 and the output contains no `httpGet` probe and no `healthPath`
- **VERIFIED BY**: `platform-e2e` `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_scenario_the_gateway_renders_no_http_probe`

#### Scenario: Disabling migrate renders the with-liveness golden

- **WHEN** `helm template team-verification platform-gitops/charts/service --namespace marketplace -f platform-gitops/envs/services/team-verification.yaml --set migrate.enabled=false` runs
- **THEN** the output is byte-identical to the golden render `platform-gitops/tests/golden/team-verification.with-liveness.yaml`
- **VERIFIED BY**: `platform-e2e` `platform-gitops/tests/test_chart_render.py` `test_default_render_matches_the_with_liveness_golden`

### Requirement: Deployed overlays declare ENV for every service with a strict guard

The staging and prod overlays in `platform-gitops/envs/` SHALL set `ENV` to `staging` and `production` for every Go service, namely team-chat, team-verification, team-search, team-audit, team-notification, team-promotion, team-payment, team-engagement, team-domain, team-gateway, team-order, team-identity and team-referral. The baseline `envs/services/<svc>.yaml` and the argocd inline block SHALL set `ENV: "local"`. The raw-manifest overlays of search-indexer, team-analytics consumer and ga4-relay SHALL set `ENV` to `staging` and `production`. A missing overlay would silently run the service with local defaults, so the overlay for every service in the ApplicationSet list SHALL exist and SHALL not set `ENV` to `local`.

#### Scenario: The rendered gateway knows its environment

- **WHEN** `charts/service` is rendered for team-gateway against the staging overlay and again against the prod overlay
- **THEN** the gateway container has `ENV` "staging" and "production" respectively
- **VERIFIED BY**: `platform-e2e` `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_every_go_service_renders_strict_env`

#### Scenario: Every Go service renders its strict environment

- **WHEN** `charts/service` is rendered for each of the thirteen chart-based Go services against the staging layering and then the prod layering (`envs/<env>/values.yaml`, `envs/services/<svc>.yaml`, `envs/<env>/services.yaml`, `envs/<env>/services/<svc>.yaml`)
- **THEN** every container has `ENV` "staging" in the first render and "production" in the second render
- **VERIFIED BY**: `platform-e2e` `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_every_go_service_renders_strict_env`; `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_every_go_service_renders_strict_env`

#### Scenario: A service without an overlay is flagged

- **WHEN** the list of services in `argocd/apps/appset-services.yaml` is compared with the files in `envs/staging/services` and `envs/prod/services`
- **THEN** every Go service in the list has an overlay file in both directories, and the check fails naming any that has none
- **VERIFIED BY**: `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_every_appset_go_service_has_both_overlays`

#### Scenario: The argocd inline block mirrors the baseline

- **WHEN** the inline `values:` of `argocd/apps/team-<svc>.yaml` is compared with `envs/services/team-<svc>.yaml` for each Go service
- **THEN** the `env`, `probes`, `grpcPort` and `migrate` keys are equal, except for the closed allow-list of keys that may differ: `env.MOCK_DATA` (team-payment only, value `payment-provider`, inline block only) and `env.LOG_KEY_FP_SECRET` (team-engagement with `local-e2e-log-key-fp-secret` and team-order with `local-dev-key-fp-secret` only, inline block only)
- **VERIFIED BY**: `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_inline_mirror_equals_baseline`

### Requirement: Every database service migrates through a PreSync Job running the service image

For each Go service that owns a Postgres database (team-chat, team-verification, team-search, team-audit, team-notification, team-promotion, team-payment, team-engagement, team-domain, team-order, team-identity, team-referral), `charts/service` SHALL render, when `migrate.enabled` is true, one `batch/v1` Job named `<name>-migrate` with the Argo CD annotations `argocd.argoproj.io/hook: PreSync` and `argocd.argoproj.io/hook-delete-policy: BeforeHookCreation`, the same image as the Deployment, `args: ["migrate","up"]`, `backoffLimit` 2, `activeDeadlineSeconds` 600, `restartPolicy: Never`, no `sync-wave` annotation (default wave 0, later than the `-1` wave of the secret resources), `ENV` from the service values and `DATABASE_URL` from the service's Vault-synced Secret (`envFrom` `<name>-env`) when `secrets.enabled` is true, or from `env.DATABASE_URL` of the values (no `envFrom`) when it is false, and no volume. The Deployment container `args` SHALL never contain `migrate`. When the Job fails (a pod fails more than `backoffLimit` times or runs past `activeDeadlineSeconds`), the sync SHALL fail; for every rollout other than the first rollout of an outbox service the old pods SHALL keep running, and the first rollout of an outbox service follows the failure rule of the rollout requirement below. `migrate.enabled` SHALL default to false, so a chart render without it is byte-identical to the previous one. Services without a database (team-gateway, team-analytics, team-search indexer) SHALL render no migrate Job. The baseline and argocd inline block of every database service SHALL set `migrate.enabled: true`.

#### Scenario: A database service renders one PreSync migrate Job

- **WHEN** `charts/service` is rendered for team-order against its baseline values and the staging overlay
- **THEN** exactly one `Job` named `team-order-migrate` is rendered with hook `PreSync`, delete policy `BeforeHookCreation`, `backoffLimit` 2, `activeDeadlineSeconds` 600, `args` `migrate` and `up`, the Deployment's image, `ENV` "staging" and `envFrom` secret `team-order-env`
- **VERIFIED BY**: `platform-e2e` `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_database_service_renders_one_presync_migrate_job`

#### Scenario: Every database service renders a migrate Job and no other service does

- **WHEN** `charts/service` is rendered for each of the thirteen chart-based Go services and team-frontend against its baseline values
- **THEN** the twelve database services listed in the requirement (including team-referral) render one migrate Job each, and team-gateway and team-frontend render none
- **VERIFIED BY**: `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_only_for_database_services`

#### Scenario: The migrate Job is absent when disabled

- **WHEN** `charts/service` is rendered for team-verification with `migrate.enabled=false`
- **THEN** no `Job` is rendered
- **VERIFIED BY**: `platform-e2e` `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_absent_when_disabled`

#### Scenario: The secret exists before the migrate Job runs

- **WHEN** `charts/service` is rendered for team-order with `migrate.enabled=true` and `secrets.enabled=true`
- **THEN** the ServiceAccount, SecretStore and ExternalSecret carry the hook `PreSync` with sync-wave `-1`, and the Job carries the hook `PreSync` and no `sync-wave` annotation (wave 0, later)
- **VERIFIED BY**: `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_secret_resources_precede_migrate_job`

#### Scenario: A failing migrate Job is bounded and fails the sync

- **WHEN** `charts/service` is rendered for team-order with `migrate.enabled=true`
- **THEN** the Job has `backoffLimit` 2, `activeDeadlineSeconds` 600, `restartPolicy: Never` and the hook `PreSync`, so a Job that fails three pod attempts or runs past 600 s fails the sync before the Deployment is applied
- **VERIFIED BY**: `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_failure_bounds`

#### Scenario: The migrate Job renders without an ExternalSecret

- **WHEN** `charts/service` is rendered for team-order with `migrate.enabled=true`, `secrets.enabled=false` and `--set env.DATABASE_URL=postgres://x/y`
- **THEN** the Job renders with `ENV` and `DATABASE_URL` `postgres://x/y` in `env`, no `envFrom`, and no ServiceAccount, SecretStore or ExternalSecret with a hook annotation is rendered
- **VERIFIED BY**: `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_without_secrets`

#### Scenario: The Deployment never migrates at boot

- **WHEN** the Deployment of every database service is rendered against its baseline values with `migrate.enabled=true`
- **THEN** no container `args` or `command` of the Deployment contains `migrate`, and the only container running `migrate up` is the Job
- **VERIFIED BY**: `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_deployment_never_runs_migrate`

#### Scenario: The Job takes no migrations from a mounted volume

- **WHEN** the rendered migrate Job of any service is inspected
- **THEN** it is rendered without `volumes` and without `volumeMounts`, so a missing migrations directory cannot fail it
- **VERIFIED BY**: `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_has_no_volume`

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

### Requirement: Dead-letter topics are provisioned with explicit retention

`platform-gitops/platform/infra/redpanda.yaml` SHALL create `analytics.events.dlq`, `listing.events.analytics.dlq`, `identity.events.dlq` and `identity.events.referral.dlq` in staging and prod with `retention.ms=604800000` (7 days), applied on create and by an alter so that an existing topic converges. The local compose `redpanda-init` creates the same four topics with the broker default retention; no retention is set locally because the local stack is disposable.

#### Scenario: The dead-letter topics have a seven-day retention in staging and prod

- **WHEN** `platform-gitops/platform/infra/redpanda.yaml` is read
- **THEN** `analytics.events.dlq`, `listing.events.analytics.dlq`, `identity.events.dlq` and `identity.events.referral.dlq` are each created with `retention.ms=604800000` and altered to the same value
- **VERIFIED BY**: `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_dlq_topics_have_seven_day_retention`

#### Scenario: A dead-letter topic without retention is rejected

- **WHEN** every topic in the dead-letter loop of `platform-gitops/platform/infra/redpanda.yaml` is checked for a `retention.ms` setting
- **THEN** the check fails naming any of the four topics that has none, and passes when all four carry `604800000`
- **VERIFIED BY**: `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_dlq_topics_have_seven_day_retention`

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
- **THEN** it renders one PreSync Job with `args` `migrate` and `up`, `migrate.enabled` is `true` in the baseline and the inline block, and `team-referral-migrate` uses the service image with `command: ["migrate","up"]` and no volume
- **VERIFIED BY**: `platform-gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_only_for_database_services`; `scripts/asdlc/tests/test_compose_deploy_go_sdk_v1.py` `test_migrate_services_run_service_image`

## REMOVED Requirements

### Requirement: team-sharing and team-referral migrate through a migrate up subcommand

**Reason**: `team-sharing` is merged into `team-referral` (ADR-0022), so one binary applies the one migration.
**Migration**: "team-referral migrates through a migrate up subcommand" keeps every other scenario. Recreate `referral_db`; `sharing_db` is no longer used.
