## ADDED Requirements

### Requirement: Every database service migrates through a PreSync Job of its own

For each chart service with a database, `infra/gitops/chart` SHALL render one Job `<name>-migrate` when `migrate.enabled` is true: hook `PreSync`, delete policy
`BeforeHookCreation`, `backoffLimit` 2, `activeDeadlineSeconds` 600, `restartPolicy: Never` and no volume. It SHALL run the image in `migrate.image` with the
name of the service as its only argument, read `DATABASE_URL` from the Secret `<name>-migrate`, and run as the ServiceAccount `<name>-migrate` without a mounted
token. The Deployment SHALL read only the Secret `<name>-env` and SHALL never migrate. The Deployment object, not its pod template, SHALL carry the tag of the
migration image, so that a release with only new SQL starts the Job and restarts no pod. A chart with `migrate.enabled` and without a Secret SHALL fail to render.
When the Job fails, the sync SHALL fail and the old pods SHALL keep running, except in the first rollout of an outbox service (see below).

#### Scenario: A database service renders one PreSync migrate Job
- **WHEN** the chart is rendered for `order`
- **THEN** exactly one Job `order-migrate` has the hook, bounds, image `agora-ordering-migrations`, argument `order`, Secret and ServiceAccount of the requirement
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_database_service_renders_one_presync_migrate_job`

#### Scenario: Every database service renders a migrate Job and no other service does
- **WHEN** the chart is rendered for each Go service and `buyer`
- **THEN** the services with a database in `units.yaml` render one migrate Job each, and `gateway` and `buyer` render none
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_only_for_database_services`

#### Scenario: The migrate Job is absent when disabled
- **WHEN** the chart is rendered for `verification` with `migrate.enabled=false`
- **THEN** no Job is rendered
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_absent_when_disabled`

#### Scenario: The pod cannot read the migration credential
- **WHEN** the Deployment and the Job of every database service are compared
- **THEN** they share no Secret and no ServiceAccount, and the Job mounts no token
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_the_migrate_job_never_shares_a_credential_with_the_pod`

#### Scenario: The secret exists before the migrate Job runs
- **WHEN** the steps of `make -C infra/cluster dev-cluster-up` are read
- **THEN** the script that creates the Secrets of `dev` runs before the ApplicationSets of `dev` are applied
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_the_secrets_exist_before_the_first_sync`

#### Scenario: The ServiceAccount exists before the migrate Job runs
- **WHEN** the chart is rendered for `order`
- **THEN** the ServiceAccount of the Job has the hook `PreSync` in wave `-1`, and the Job has no wave (0, later)
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_secret_resources_precede_migrate_job`

#### Scenario: A failing migrate Job is bounded and fails the sync
- **WHEN** the chart is rendered for `order`
- **THEN** the Job has `backoffLimit` 2, `activeDeadlineSeconds` 600, `restartPolicy: Never` and the hook `PreSync`, so three failed pods or 600 s fail the sync before the Deployment is applied
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_failure_bounds`

#### Scenario: A migrate Job without a Secret is refused
- **WHEN** the chart is rendered with `migrate.enabled=true` and `secrets.enabled=false`
- **THEN** rendering fails and names the setting
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_a_migrate_job_without_a_secret_is_refused`

#### Scenario: The Deployment never migrates at boot
- **WHEN** the Deployment of every database service is rendered
- **THEN** no `args` or `command` of it contains `migrate`, and only the Job runs the migration image
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_deployment_never_runs_migrate`

#### Scenario: The Job takes no migrations from a mounted volume
- **WHEN** the migrate Job of any service is rendered
- **THEN** it has no `volumes` and no `volumeMounts`
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_has_no_volume`

#### Scenario: New SQL starts the Job and restarts no pod
- **WHEN** only the tag of the migration image changes
- **THEN** the annotation of the Deployment object changes and its pod template does not
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_a_new_migration_image_changes_only_the_deployment_object`

### Requirement: Compose runs the migration image of each context and carries no removed flag

In `infra/compose/services.yaml`, every `<svc>-migrate` service SHALL run `agora-<context>-migrations:local`, built by `infra/docker/migrations.Dockerfile`, with `command: ["<svc>"]`, only `DATABASE_URL` with the login `<svc>_migrator`, `restart: "no"` and no volume, and the service itself SHALL log in as `<svc>_app`; the service SHALL `depends_on` it with `condition: service_completed_successfully`. Every Go service block, including the `analytics` ga4-relay, SHALL set `ENV=local`, and every one except `gateway` SHALL set `GRPC_REFLECTION_ENABLED=true` (`gateway` serves the public edge, where reflection stays off), and the ga4-relay block SHALL also set `GRPC_PORT=50059`. No Go service block SHALL contain any of the removed keys `DATABASE_ENABLED`, `KAFKA_ENABLED`, `OUTBOX_ENABLED`, `OUTBOX_MAX_ATTEMPTS`, `OUTBOX_CLAIM_LOCK_SECONDS`, `FEATURE_FLAGS_ENABLED`, `FEATURE_FLAGS_EVAL_TIMEOUT_MS`, `IDENTITY_CONSUMER_ENABLED`, `PAYMENT_SETTLEMENT_CONSUMER_ENABLED`, `ENGAGEMENT_OUTBOX_RELAY_INTERVAL`, `MOCK_PAYMENTS`, `EDGE_REFLECTION_ENABLED`, `GA4_EXPORT_SOURCE`, `GA4_RELAY_PROBE_PORT`, `UPSTREAM_CALL_TIMEOUT_SECONDS` or `HTTP_PORT` (`gateway`), and the file SHALL parse with `docker compose config -q`.

#### Scenario: A migrate service runs the migration image of its context

- **WHEN** the `<svc>-migrate` blocks of `infra/compose/services.yaml` are read
- **THEN** each has the image and the build of its context, the name of the unit as its command, only `DATABASE_URL` and no volume
- **VERIFIED BY**: `tools/asdlc/tests/test_compose_go_services.py` `test_a_migrate_service_runs_the_migration_image_of_its_context`

#### Scenario: A Go service waits for its migration and no removed key remains

- **WHEN** every Go service block of the parsed compose file is inspected
- **THEN** each database service has `depends_on` its migrate service with `service_completed_successfully`, each block has `ENV=local`, each block except `gateway` has `GRPC_REFLECTION_ENABLED=true` and `gateway` has no `GRPC_REFLECTION_ENABLED`, and none has a removed key
- **VERIFIED BY**: `tools/asdlc/tests/test_compose_deploy_go_sdk_v1.py` `test_go_services_depend_on_migrate_and_carry_no_removed_key`, `test_go_services_enable_reflection_locally`

#### Scenario: The relay block sets its gRPC port and environment

- **WHEN** the `ga4-relay` block of the parsed compose file is read
- **THEN** it sets `GRPC_PORT=50059`, `ENV=local` and `GRPC_REFLECTION_ENABLED=true`, and sets no `GA4_RELAY_PROBE_PORT`
- **VERIFIED BY**: `tools/asdlc/tests/test_compose_deploy_go_sdk_v1.py` `test_relay_sets_grpc_port_and_env`

#### Scenario: The gateway listens on GRPC_PORT

- **WHEN** the `gateway` block is parsed
- **THEN** it sets `GRPC_PORT=8080` and `ENV=local`, publishes `8080:8080` and sets neither `HTTP_PORT` nor `EDGE_REFLECTION_ENABLED`
- **VERIFIED BY**: `tools/asdlc/tests/test_compose_deploy_go_sdk_v1.py` `test_gateway_uses_grpc_port`

#### Scenario: The new dead-letter topics are created locally

- **WHEN** the `redpanda-init` command of the compose file is read
- **THEN** it creates `analytics.events.dlq`, `listing.events.analytics.dlq` and `identity.events.dlq`
- **VERIFIED BY**: `tools/asdlc/tests/test_compose_deploy_go_sdk_v1.py` `test_redpanda_init_creates_new_dlq_topics`

#### Scenario: The compose file parses

- **WHEN** `docker compose -f compose.yaml -f infra/compose/services.yaml config -q` runs
- **THEN** it exits 0, and the command fails the test rather than skipping when the `docker` binary is absent
- **VERIFIED BY**: `tools/asdlc/tests/test_compose_deploy_go_sdk_v1.py` `test_compose_config_parses`

#### Scenario: A service and its migrate job use different logins
- **WHEN** the `DATABASE_URL` of each service and of its migrate job are compared
- **THEN** the service logs in as `<svc>_app` and never as the migrator, and both name the same database
- **VERIFIED BY**: `tools/asdlc/tests/test_compose_go_services.py` `test_a_service_and_its_migrate_job_use_different_logins`

### Requirement: Compose and the cluster make the same roles

The bootstrap script of compose and of the cluster SHALL be the same but for its head, which names the units and where a password comes from. Compose SHALL use
fixed local passwords. On the cluster every database password SHALL be generated, the one of the superuser included, and SHALL NOT be in Git.

#### Scenario: The two bootstrap scripts are the same
- **WHEN** the script of compose and the one in the Postgres manifest are compared without their head
- **THEN** they are equal, and neither misses a unit
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_compose_and_the_cluster_share_one_bootstrap`

#### Scenario: No database password is committed for the cluster
- **WHEN** the manifests of the cluster are read
- **THEN** none holds a database password or an address with one
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_no_manifest_holds_a_database_password`

#### Scenario: A password never shows in a process list
- **WHEN** the commands of both bootstrap scripts are read
- **THEN** no password is an argument of `psql`; each one is passed in the environment of the call
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_no_password_is_an_argument_of_a_command`

#### Scenario: The Job that sets the passwords does not run as root
- **WHEN** the Job `postgres-users` is read
- **THEN** it runs as the user `postgres` without privilege escalation, and neither it nor the server mounts a token
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_the_job_that_sets_the_passwords_does_not_run_as_root`

## MODIFIED Requirements

### Requirement: Local compose gives ai no database credentials

ai owns no database and has no database settings, so the root compose file SHALL NOT give it any `POSTGRES_*`,
`DATABASE_*`, `DB_*` or `PG*` variable, and in particular never the credentials of another service: no variable SHALL hold
the address of a Postgres database, whatever the login in it. Its only secret is
`AUTH_API_KEYS` (sha256 digests of API tokens), which defaults to the digests of the local placeholder tokens and can be
replaced through `AI_AUTH_API_KEYS`, documented in the root `.env.example`.

#### Scenario: The ai container does not hold database credentials

- **WHEN** the environment of the `ai` container is read from the compose file
- **THEN** none of its variables starts with `POSTGRES`, `DATABASE`, `DB_` or `PG`, and none holds a `postgres://` or `postgresql://` address
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_compose_wiring.py` `test_ai_container_holds_no_database_credentials`

### Requirement: A service reads one Secret of its namespace

With `secrets.enabled: true` the chart SHALL make the container read the Secret `<name>-env` and the migrate Job read the Secret `<name>-migrate` of their own namespace through `envFrom`. It SHALL render no Secret, no resource of a secret operator, and no ServiceAccount except `<name>-migrate`, the one of the Job. The environment creates the Secrets. `secrets.keys` in `services/<svc>.yaml` SHALL name the keys that `<name>-env` holds. No values file and no raw manifest SHALL contain a value of `LOG_KEY_FP_SECRET`, `GA4_API_SECRET`, `DATABASE_URL`, `REFRESH_TOKEN_HMAC_SECRET`, `STORAGE_ACCESS_KEY` or `STORAGE_SECRET_KEY`. The manifests of `analytics`, which nothing deploys, still name an ExternalSecret.

#### Scenario: The pod and the migrate Job read one Secret

- **WHEN** every service with `secrets.enabled` in its settings is rendered with `secrets.enabled=true`
- **THEN** the container reads only the Secret `<name>-env`, the migrate Job reads only `<name>-migrate`, and the output holds only kinds of Kubernetes itself, no Secret, and no ServiceAccount except the one of the Job
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_the_pod_and_the_migrate_job_read_one_secret`

#### Scenario: The analytics consumer reads its secret through an ExternalSecret

- **WHEN** `platform/analytics` is built with kustomize
- **THEN** an `ExternalSecret` `analytics` reading `analytics/config` into Secret `analytics-env` is present and the consumer container takes `LOG_KEY_FP_SECRET` from it
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_analytics_consumer_has_external_secret`

#### Scenario: No literal secret is committed for a deployed environment

- **WHEN** the chart values, `services/`, `envs/` and the raw manifests of `analytics` and search-indexer are scanned for a non-empty literal value of those keys
- **THEN** none is found
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_no_literal_secret_in_committed_values`

## REMOVED Requirements

### Requirement: referral migrates through a migrate up subcommand

**Reason**: The service no longer holds or applies its migrations.
**Migration**: "Every database service migrates through a PreSync Job of its own" and "Compose runs the migration image of each context".

### Requirement: Every database service migrates through a PreSync Job running the service image

**Reason**: The Job ran the image and the credential of the service, so a service could change its own schema.
**Migration**: "Every database service migrates through a PreSync Job of its own".

### Requirement: Compose runs migrations with the service image and carries no removed flag

**Reason**: The Job ran the image and the credential of the service, so a service could change its own schema.
**Migration**: "Compose runs the migration image of each context and carries no removed flag".
