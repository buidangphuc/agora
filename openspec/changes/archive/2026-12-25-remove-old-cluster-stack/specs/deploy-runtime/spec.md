## ADDED Requirements

### Requirement: A service reads one Secret of its namespace

With `secrets.enabled: true` the chart SHALL make the container and the migrate Job read the Secret `<name>-env` of their own namespace through `envFrom`, and SHALL render no Secret, no ServiceAccount and no resource of a secret operator. The environment creates the Secret. `secrets.keys` in `services/<svc>.yaml` SHALL name the keys the Secret holds. No values file and no raw manifest SHALL contain a value of `LOG_KEY_FP_SECRET`, `GA4_API_SECRET`, `DATABASE_URL`, `REFRESH_TOKEN_HMAC_SECRET`, `STORAGE_ACCESS_KEY` or `STORAGE_SECRET_KEY`. The manifests of `analytics`, which nothing deploys, still name an ExternalSecret.

#### Scenario: The pod and the migrate Job read one Secret

- **WHEN** every service with `secrets.enabled` in its settings is rendered with `secrets.enabled=true`
- **THEN** the container and the migrate Job read the Secret `<name>-env`, and the output holds only kinds of Kubernetes itself and no ServiceAccount or Secret
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_the_pod_and_the_migrate_job_read_one_secret`

#### Scenario: The analytics consumer reads its secret through an ExternalSecret

- **WHEN** `platform/analytics` is built with kustomize
- **THEN** an `ExternalSecret` `analytics` reading `analytics/config` into Secret `analytics-env` is present and the consumer container takes `LOG_KEY_FP_SECRET` from it
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_analytics_consumer_has_external_secret`

#### Scenario: No literal secret is committed for a deployed environment

- **WHEN** the chart values, `services/`, `envs/` and the raw manifests of `analytics` and search-indexer are scanned for a non-empty literal value of those keys
- **THEN** none is found
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_no_literal_secret_in_committed_values`

### Requirement: The ML, data and monitoring manifests are kept but not deployed

The folders `analytics`, `featurestore`, `finetune`, `forecast`, `mlflow`, `modelserve`, `monitoring`, `recsys` and `search-indexer` of `infra/gitops/platform` SHALL stay as manifests that no environment deploys, and `infra/gitops/platform/README.md` SHALL say so. They still name the namespace `marketplace`, a Vault and operators that no cluster has.

#### Scenario: Nothing deploys the kept folders

- **WHEN** the stores of `dev`, the stores a preview can ask for, the paths of the ApplicationSets and the README are read
- **THEN** none of the nine folders is deployed, every other folder with stores is, and the README names all nine; the check fails for a new folder that is neither deployed nor on the list
- **VERIFIED BY**: `infra/gitops/tests/test_service_layout.py` `test_nothing_deploys_the_ml_data_and_monitoring_folders`

## MODIFIED Requirements

### Requirement: gRPC services are health-probed

The shared `infra/gitops/chart` chart SHALL, when a service declares a `grpcPort`, render Kubernetes native gRPC `readinessProbe`, `livenessProbe` and `startupProbe` against that port, so a gRPC service that is not yet ready is kept out of endpoints, a hung one is restarted, and a slow-starting one is not killed during boot. Every Go service on the platform (`chat`, `verification`, `search`, `audit`, `notification`, `promotion`, `payment`, `engagement`, `listing`, `gateway`, `order`, `identity`, `referral`, and the `analytics` consumer and ga4-relay) SHALL declare `grpcPort` (or the raw-manifest equivalent) and SHALL set `probes.livenessService: liveness`, so the `livenessProbe` names the health service `liveness`, which does not depend on Postgres or any upstream, while the `readinessProbe` and `startupProbe` carry no service name and follow the overall status (readiness is Postgres and required upstream checks only; no probe checks Kafka). Because Kubernetes permits only one probe of each kind per container, `grpcPort` and `healthPath` are mutually exclusive; `gateway` is probed over gRPC on its `GRPC_PORT` (8080) and only HTTP-only services (`buyer`) use `healthPath`.

#### Scenario: gRPC service renders all three probes

- **WHEN** `helm template` renders `infra/gitops/chart` for a service with `grpcPort` set (`listing`, port 50051) against its baseline values
- **THEN** the Deployment container has a `readinessProbe`, a `livenessProbe` and a `startupProbe`, each a `grpc:` probe on port 50051, and only the `livenessProbe` has `service: liveness`
- **VERIFIED BY**: `e2e` `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_every_go_service_probes_liveness_by_name`

#### Scenario: HTTP service also gets liveness and startup

- **WHEN** `helm template` renders `infra/gitops/chart` for a service with `healthPath` set (`buyer`)
- **THEN** the container includes an HTTP `readinessProbe` (as today) plus HTTP `livenessProbe` and `startupProbe` on the same path and port
- **VERIFIED BY**: `e2e` `infra/gitops/tests/test_chart_render.py` `test_http_service_ignores_the_liveness_service_value`

#### Scenario: Every Go service renders a liveness probe by name

- **WHEN** `helm template` renders `infra/gitops/chart` for each of the thirteen chart-based Go services against its baseline values
- **THEN** each Deployment's `livenessProbe.grpc.service` equals `liveness` and each `readinessProbe.grpc` and `startupProbe.grpc` has no `service` key
- **VERIFIED BY**: `e2e` `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_every_go_service_probes_liveness_by_name`; `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_every_go_service_probes_liveness_by_name`

#### Scenario: The gateway renders no HTTP probe

- **WHEN** `helm template` renders `infra/gitops/chart` for `gateway` against its baseline values
- **THEN** the container has `grpc:` probes on port 8080 and the output contains no `httpGet` probe and no `healthPath`
- **VERIFIED BY**: `e2e` `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_scenario_the_gateway_renders_no_http_probe`

#### Scenario: Disabling migrate renders the with-liveness golden

- **WHEN** `helm template verification infra/gitops/chart --namespace agora-dev -f infra/gitops/services/verification.yaml -f infra/gitops/envs/dev/values.yaml` runs with `secrets.enabled=true`, `migrate.enabled=false`, `networkPolicy.enabled=true` and the image tag `local`
- **THEN** the output is byte-identical to the golden render `infra/gitops/tests/golden/verification.with-liveness.yaml`
- **VERIFIED BY**: `e2e` `infra/gitops/tests/test_chart_render.py` `test_default_render_matches_the_with_liveness_golden`

### Requirement: Every database service migrates through a PreSync Job running the service image

For each Go service that owns a Postgres database (`chat`, `verification`, `search`, `audit`, `notification`, `promotion`, `payment`, `engagement`, `listing`, `order`, `identity`, `referral`), `infra/gitops/chart` SHALL render, when `migrate.enabled` is true, one `batch/v1` Job named `<name>-migrate` with the Argo CD annotations `argocd.argoproj.io/hook: PreSync` and `argocd.argoproj.io/hook-delete-policy: BeforeHookCreation`, the same image as the Deployment, `args: ["migrate","up"]`, `backoffLimit` 2, `activeDeadlineSeconds` 600, `restartPolicy: Never`, no `sync-wave` annotation, `ENV` and the other keys of `global.env` from the environment file and `DATABASE_URL` from the Secret of the service (`envFrom` `<name>-env`) when `secrets.enabled` is true, or from `env.DATABASE_URL` of the values (no `envFrom`) when it is false, and no volume. The Deployment container `args` SHALL never contain `migrate`. When the Job fails (a pod fails more than `backoffLimit` times or runs past `activeDeadlineSeconds`), the sync SHALL fail; for every rollout other than the first rollout of an outbox service the old pods SHALL keep running, and the first rollout of an outbox service follows the failure rule of the rollout requirement below. `migrate.enabled` SHALL default to false, so a chart render without it is byte-identical to the previous one. Services without a database (`gateway`, `analytics`, `search` indexer) SHALL render no migrate Job. The file `infra/gitops/services/<name>.yaml` of every database service SHALL set `migrate.enabled: true`.

#### Scenario: A database service renders one PreSync migrate Job

- **WHEN** `infra/gitops/chart` is rendered for `order` with `global.env.ENV` set to "staging"
- **THEN** exactly one `Job` named `order-migrate` is rendered with hook `PreSync`, delete policy `BeforeHookCreation`, `backoffLimit` 2, `activeDeadlineSeconds` 600, `args` `migrate` and `up`, the Deployment's image, `ENV` "staging" and `envFrom` secret `order-env`
- **VERIFIED BY**: `e2e` `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_database_service_renders_one_presync_migrate_job`

#### Scenario: Every database service renders a migrate Job and no other service does

- **WHEN** `infra/gitops/chart` is rendered for each of the thirteen chart-based Go services and `buyer` against its baseline values
- **THEN** the twelve database services listed in the requirement (including `referral`) render one migrate Job each, and `gateway` and `buyer` render none
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_only_for_database_services`

#### Scenario: The migrate Job is absent when disabled

- **WHEN** `infra/gitops/chart` is rendered for `verification` with `migrate.enabled=false`
- **THEN** no `Job` is rendered
- **VERIFIED BY**: `e2e` `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_absent_when_disabled`

#### Scenario: The secret exists before the migrate Job runs

- **WHEN** the steps of `make -C infra/cluster dev-cluster-up` are read
- **THEN** the script that creates the Secrets of `dev` runs before the ApplicationSets of `dev` are applied
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_the_secrets_exist_before_the_first_sync`

#### Scenario: A failing migrate Job is bounded and fails the sync

- **WHEN** `infra/gitops/chart` is rendered for `order` with `migrate.enabled=true`
- **THEN** the Job has `backoffLimit` 2, `activeDeadlineSeconds` 600, `restartPolicy: Never` and the hook `PreSync`, so a Job that fails three pod attempts or runs past 600 s fails the sync before the Deployment is applied
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_failure_bounds`

#### Scenario: The migrate Job renders without an ExternalSecret

- **WHEN** `infra/gitops/chart` is rendered for `order` with `migrate.enabled=true`, `secrets.enabled=false` and `--set env.DATABASE_URL=postgres://x/y`
- **THEN** the Job renders with `ENV` and `DATABASE_URL` `postgres://x/y` in `env`, and no `envFrom`
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_without_secrets`

#### Scenario: The Deployment never migrates at boot

- **WHEN** the Deployment of every database service is rendered against its baseline values with `migrate.enabled=true`
- **THEN** no container `args` or `command` of the Deployment contains `migrate`, and the only container running `migrate up` is the Job
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_deployment_never_runs_migrate`

#### Scenario: The Job takes no migrations from a mounted volume

- **WHEN** the rendered migrate Job of any service is inspected
- **THEN** it is rendered without `volumes` and without `volumeMounts`, so a missing migrations directory cannot fail it
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_has_no_volume`

### Requirement: The first rollout of an outbox service never runs two relayers

The chart SHALL accept an opt-in `strategy` value that renders the Deployment `spec.strategy` verbatim and renders nothing when the value is empty. The rollout runbook `docs/runbooks/outbox-first-rollout.md` SHALL order the first rollout of `chat`, `payment`, `engagement`, `listing`, `order` and `identity` as: (1) disable Argo CD auto-sync and `selfHeal` for the Application (`argocd app set <app> --sync-policy none`) so that it cannot revert the scale-down (the ApplicationSet must ignore differences in `syncPolicy`); (2) scale the old Deployment to 0 with `kubectl scale` and wait until no pod of it runs; (3) commit the image bump together with the one-line edit in `services/<svc>.yaml` `strategy: {type: Recreate}` and sync once, which runs the PreSync migrate Job (it requeues rows parked as `failed`) and then starts the new pods; (4) re-enable auto-sync and `selfHeal` and remove the `strategy` line in a follow-up commit. Published outbox rows SHALL be purged after 7 days by the service, with no deploy step.

In this first rollout the old pods are already at 0 when the Job runs, so a failed Job leaves the service down. The runbook SHALL state that outcome and its bound: the on-call operator restores service within 30 minutes of the failed sync, by fixing the cause and re-syncing, or by scaling the old Deployment back up on the old image (allowed only while the new outbox table holds no rows, because the old relayer ignores `seq`); the runbook SHALL name the check for that (`SELECT count(*)` of the outbox table is 0). The 30 minute bound is an operator action; it is verified by the document content only. Every other rollout keeps the old pods running when the Job fails.

#### Scenario: The strategy value renders a Recreate Deployment

- **WHEN** `helm template` renders `infra/gitops/chart` for `order` with the value `strategy.type=Recreate` (passed with `--set` in the render test only; the runbook sets it in the service file)
- **THEN** the Deployment has `spec.strategy.type` equal to `Recreate`
- **VERIFIED BY**: `e2e` `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_strategy_value_renders_recreate_deployment`

#### Scenario: Recreate is never committed to a deployed overlay

- **WHEN** `services/`, `envs/` and the chart defaults are scanned for `strategy`
- **THEN** none sets it, so every later rollout uses the default rolling update
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_no_committed_recreate_strategy`

#### Scenario: The migrate Job precedes the new pods

- **WHEN** the rendered resources of `order` are ordered by Argo CD phase
- **THEN** the migrate Job is in phase `PreSync` and the Deployment is a normal sync resource, so the Deployment is applied only after the Job succeeds
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_is_presync_deployment_is_not`

#### Scenario: A failed migrate Job in the first rollout is recoverable within the bound

- **WHEN** `docs/runbooks/outbox-first-rollout.md` is read
- **THEN** it contains, in order, the steps to disable auto-sync and `selfHeal`, to scale the old Deployment to 0, to sync once with the Recreate line, and to re-enable auto-sync; and it contains a failure section naming the outage, the 30 minute restore target, the two restore options and the empty-outbox-table check before scaling the old image back up
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_outbox_runbook_covers_autosync_and_failed_job`

### Requirement: One settings file per service

The settings of a service deployed by `infra/gitops/chart` SHALL live in `infra/gitops/services/<svc>.yaml`, and what one environment changes SHALL live in the files of that environment. The ApplicationSets of `dev` and of the previews SHALL read both. No ApplicationSet SHALL carry inline chart values; the ApplicationSet of `dev` passes the image tags of the release as parameters. Units with raw manifests have no settings file.

#### Scenario: The ApplicationSet serves every service file

- **WHEN** the files of `services/` and of `envs/dev/services/` are read, and each service is rendered with the value files of its ApplicationSets
- **THEN** every file holds the name of its service and renders one `Deployment` for a preview, and every service of `dev` has a file in `services/`
- **VERIFIED BY**: `infra/gitops/tests/test_service_layout.py` `test_the_applicationset_serves_every_service_file`

#### Scenario: No ApplicationSet carries inline values

- **WHEN** the Helm sources of the `dev` and preview ApplicationSets are read
- **THEN** none has `values` or `valuesObject`, the only parameters are the image tag and `migrate.tag` in `dev`, each lists `services/<svc>.yaml`, and every listed file that is not written per preview exists
- **VERIFIED BY**: `infra/gitops/tests/test_service_layout.py` `test_no_applicationset_carries_inline_values_or_a_missing_file`

#### Scenario: Every Go unit is deployed or named as left out

- **WHEN** the Go units of `units.yaml` are compared with `services/`
- **THEN** each one has a file, except `analytics` (raw manifests) and `eval` (not in the cluster)
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_every_go_unit_is_deployed_or_named_as_left_out`

### Requirement: The environment file carries what differs per environment

`envs/dev/values.yaml` and `envs/e2e.yaml` SHALL carry the registry, the policy switches and `global.env` (`ENV` and `KAFKA_BROKERS`). The image tags SHALL come from the release file in `dev` and from the file of the preview. The chart SHALL render `global.env` in the container and in the migrate Job, SHALL let `env` of the service override it, and SHALL compose the image as `<global.registry>/agora-<name>:<images.agora-<name>>` unless the service sets `image.repo`. No file of `services/` SHALL set `ENV` or `KAFKA_BROKERS`.

#### Scenario: Registry, tag and environment come from the environment file

- **WHEN** `infra/gitops/chart` is rendered for every service of `dev` and of the previews with the value files of its ApplicationSet and an image tag
- **THEN** the image of the container and of the migrate Job has the registry of the environment file and that tag, and both have every key of its `global.env`
- **VERIFIED BY**: `infra/gitops/tests/test_service_layout.py` `test_registry_tag_and_env_come_from_the_environment_file`

#### Scenario: A service value overrides the shared environment

- **WHEN** `order` is rendered with its own `env.KAFKA_BROKERS`
- **THEN** the container and the migrate Job have the value of the service, once
- **VERIFIED BY**: `infra/gitops/tests/test_service_layout.py` `test_a_service_value_overrides_the_shared_env_in_the_job_and_the_container`

#### Scenario: Every Go service renders its environment

- **WHEN** `infra/gitops/chart` is rendered for each Go service with the value files of the previews and, where it is deployed there, of `dev`
- **THEN** the container and the migrate Job have the `ENV` of the environment file, which is "local" in both
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_every_go_service_renders_the_env_of_its_environment`

#### Scenario: ENV is set by the environment file only

- **WHEN** the files of `services/` and `envs/` are read
- **THEN** no service file sets `ENV` or `KAFKA_BROKERS`, exactly one file of each environment sets `ENV`, and the check fails naming a service that sets its own
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_env_comes_from_the_environment_file_only`

### Requirement: Code, compose and cluster settings agree

Every setting that the code of a chart service requires, and every key its compose service sets to something other than the code default, SHALL reach the cluster from `services/<svc>.yaml`, `global.env`, the keys that `secrets.keys` of the service names, or its image, or SHALL be named with a reason in `infra/gitops/tests/local-only-keys.yaml`. A key on that list (the first-admin seed, mock adapters, reflection, raised local limits) SHALL be in no manifest. A service file SHALL NOT repeat a code default, except upstream addresses and the observability URLs of the gateway, and SHALL NOT hold a secret.

#### Scenario: A required key that no manifest sets is flagged

- **WHEN** the settings of each service in code and compose are compared with the keys that reach its pod
- **THEN** no key is missing unless the local-only list names it, and the check fails naming the service and the key otherwise
- **VERIFIED BY**: `infra/gitops/tests/test_config_agreement.py` `test_every_required_and_compose_key_reaches_the_cluster_or_is_local_only`, `test_the_scan_finds_the_known_required_keys`

#### Scenario: A local-only key in a manifest is flagged

- **WHEN** the local-only list is compared with the keys that reach each pod
- **THEN** none of them is set, among them `SEED_ADMIN_ENABLED` and `MOCK_DATA`
- **VERIFIED BY**: `infra/gitops/tests/test_config_agreement.py` `test_a_local_only_key_is_in_no_manifest`

#### Scenario: A repeated code default is flagged

- **WHEN** the `env` of each service file is compared with the defaults in the code
- **THEN** no value equals its default, except upstream addresses and gateway observability URLs
- **VERIFIED BY**: `infra/gitops/tests/test_config_agreement.py` `test_no_value_repeats_a_code_default`

#### Scenario: A secret in a service file is flagged

- **WHEN** the `env` of each service file is read
- **THEN** none sets a database URL, a signing or HMAC key, an API key or an object storage credential, and `secrets.keys` holds names only
- **VERIFIED BY**: `infra/gitops/tests/test_config_agreement.py` `test_secrets_are_named_not_set_in_values`

#### Scenario: Compose and the cluster create the same topics

- **WHEN** the topics created by `redpanda-init` in compose and in `platform/infra/redpanda.yaml` are compared
- **THEN** the two sets are equal
- **VERIFIED BY**: `infra/gitops/tests/test_config_agreement.py` `test_compose_and_the_cluster_create_the_same_topics`

#### Scenario: The database list equals the services with migrations

- **WHEN** `SERVICES` of `platform/postgres/postgres.yaml` is compared with the Go services that hold SQL migrations
- **THEN** the two lists are equal
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_database_services_equal_the_postgres_seed`

### Requirement: Network policies admit every declared caller

The `networkPolicy.allowFrom` of each service SHALL contain every caller that `calls` in `units.yaml` declares for it, by pod label; a caller in another namespace cannot be admitted by a pod label and is left out. A called service without a policy SHALL be one with a public ingress. `networkPolicy.enabled` in the environment file SHALL switch the policies on or off; it is off in `dev` and in previews (ADR-0010).

#### Scenario: A declared caller that a policy misses is flagged

- **WHEN** the callers of each service in `units.yaml` are compared with its `allowFrom`
- **THEN** none is missing, and the check fails naming the service and the caller otherwise
- **VERIFIED BY**: `infra/gitops/tests/test_audit_wiring_manifests.py` `test_every_declared_caller_is_admitted`

#### Scenario: The environment switches the policies

- **WHEN** each service is rendered with `networkPolicy.enabled=true` and again with `envs/e2e.yaml`
- **THEN** the first render has one policy that admits exactly `allowFrom`, and the second has none
- **VERIFIED BY**: `infra/gitops/tests/test_audit_wiring_manifests.py` `test_the_environment_switch_turns_the_policies_on_and_off`

## REMOVED Requirements

### Requirement: Chart renders a canary Rollout when progressive delivery is opted in

**Reason**: The canary existed only for the gateway of the old staging, which is deleted.

**Migration**: A release that does not get healthy is replaced by the last healthy one (`context-releases`).

### Requirement: Canary is analysed against Prometheus and auto-promotes or auto-rolls-back

**Reason**: The canary existed only for the gateway of the old staging, which is deleted.

**Migration**: A release that does not get healthy is replaced by the last healthy one (`context-releases`).

### Requirement: A canary Rollout composes with the HPA

**Reason**: The canary existed only for the gateway of the old staging, which is deleted.

**Migration**: A release that does not get healthy is replaced by the last healthy one (`context-releases`).

### Requirement: Progressive delivery runs in the staging overlay

**Reason**: The canary existed only for the gateway of the old staging, which is deleted.

**Migration**: A release that does not get healthy is replaced by the last healthy one (`context-releases`).

### Requirement: New secrets come from Vault, never from git

**Reason**: No cluster has a Vault any more.

**Migration**: `A service reads one Secret of its namespace` keeps the rule that no value is in git.
