# deploy-runtime Specification

## Purpose

The deploy-runtime capability governs how the shared Helm chart `infra/gitops/chart`
renders health probes and resources so services are safe to run beyond a local kind cluster. It
covers both service shapes on the platform — HTTP edge services (`gateway`, `buyer`,
ai HTTP) and gRPC services (`listing`, `identity`, `engagement`, `order`,
`payment`, `chat`, `notification`) — ensuring each is health-probed, restartable, and
autoscalable. Environments (staging/prod overlays) and progressive delivery (canary) are separate
capabilities/changes.

## Requirements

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

- **WHEN** `helm template verification infra/gitops/chart --namespace marketplace -f infra/gitops/envs/local.yaml -f infra/gitops/services/verification.yaml` runs with `migrate.enabled=false`, `networkPolicy.enabled=true` and the image tag `local`
- **THEN** the output is byte-identical to the golden render `infra/gitops/tests/golden/verification.with-liveness.yaml`
- **VERIFIED BY**: `e2e` `infra/gitops/tests/test_chart_render.py` `test_default_render_matches_the_with_liveness_golden`

### Requirement: Services declare resource requests so autoscaling works

The chart SHALL support per-service `resources.requests`/`limits`, and every deployed service SHALL
declare at least a CPU request. When a service enables the CPU HPA (`autoscaling.enabled: true`,
`type: cpu`), the rendered `HorizontalPodAutoscaler` SHALL target CPU utilization against that request,
and the Deployment SHALL omit a static `replicas` so the HPA owns replica count.

#### Scenario: CPU HPA renders against a declared request

- **WHEN** a service sets `resources.requests.cpu` and `autoscaling: { enabled: true, type: cpu }`
- **THEN** `helm template` emits an `autoscaling/v2` HPA with a CPU-utilization target and the Deployment
  has no hard-coded `replicas`

#### Scenario: Chart renders and lints cleanly for both service shapes

- **WHEN** `helm lint` and `helm template` run for one HTTP service and one gRPC service, and the output
  is validated with `kubectl apply --dry-run`
- **THEN** both render valid manifests with the probes and resources present, and the dry-run is accepted

### Requirement: Chart renders a canary Rollout when progressive delivery is opted in

The shared `infra/gitops/chart` chart SHALL support an opt-in `rollout.enabled` flag. When set, the chart
SHALL render an `argoproj.io/v1alpha1` `Rollout` (in place of the `Deployment`) whose `strategy.canary`
advances through staged `setWeight`/`pause` steps, and SHALL NOT render a `Deployment`. When
`rollout.enabled` is unset (the default), the chart SHALL render the `Deployment` exactly as today and no
`Rollout`. The `Rollout` and `Deployment` SHALL share one pod/container spec (image, ports, probes,
resources, env, secrets) so the two shapes cannot drift.

#### Scenario: Opting in renders a Rollout, not a Deployment

- **WHEN** `helm template` renders `infra/gitops/chart` for a service with `rollout.enabled: true`
- **THEN** the output contains a `kind: Rollout` (`apiVersion: argoproj.io/v1alpha1`) with a
  `strategy.canary` block of `setWeight`/`pause` steps, and contains no `kind: Deployment`

#### Scenario: Default render is unchanged

- **WHEN** `helm template` renders `infra/gitops/chart` for a service that does not set `rollout.enabled`
- **THEN** the output contains a `kind: Deployment` with the same probes and resources as today and no
  `kind: Rollout`

### Requirement: Canary is analysed against Prometheus and auto-promotes or auto-rolls-back

When `rollout.enabled`, the chart SHALL render an `AnalysisTemplate` whose Prometheus provider points at
the in-cluster Prometheus (`http://prometheus.marketplace.svc:9090`, overridable) and whose metrics cover
error-rate, latency, and request-rate sanity for the service, driven by `rollout.analysis.*` values. The
`Rollout` SHALL reference this `AnalysisTemplate` from its canary steps so that a canary breaching a
metric's `failureLimit` is rolled back to the stable version automatically, and a canary that passes is
promoted to the next weight automatically.

#### Scenario: Rollout wires canary analysis to Prometheus

- **WHEN** `helm template` renders `infra/gitops/chart` for a service with `rollout.enabled: true`
- **THEN** the output includes a `kind: AnalysisTemplate` with a `prometheus` provider addressing
  `http://prometheus.marketplace.svc:9090` and error-rate/latency/rps metrics, and the `Rollout`'s canary
  steps reference that template by name with a `failureLimit` that triggers rollback

### Requirement: A canary Rollout composes with the HPA

When `rollout.enabled` and CPU autoscaling is enabled, the rendered `HorizontalPodAutoscaler`
`scaleTargetRef` SHALL point at the `Rollout` (`apiVersion: argoproj.io/v1alpha1`, `kind: Rollout`), not
the `Deployment`, and the `Rollout` SHALL omit a static `replicas` so the HPA owns replica count.

#### Scenario: HPA targets the Rollout

- **WHEN** a service sets `rollout.enabled: true` and `autoscaling: { enabled: true, type: cpu }`
- **THEN** `helm template` emits an `autoscaling/v2` HPA whose `scaleTargetRef` is `kind: Rollout`
  (`apiVersion: argoproj.io/v1alpha1`) and the `Rollout` has no hard-coded `replicas`

### Requirement: ai accepts traffic only from its gRPC callers and Prometheus

The ai deployment SHALL ship an ingress NetworkPolicy that admits only these pods:
- `app: gateway`, the edge caller;
- `app: search-indexer`, the caller of the internal `AIService.ClassifyTags` (scope `ai.classify`);
- `app: listing`, the caller of the internal `AIService.ScreenListing` (listing screening before publish);
- `app: prometheus`, the KEDA scaling metric source.

#### Scenario: ai renders an ingress allow-list

- **WHEN** `infra/gitops/chart` is rendered for ai with its service values
- **THEN** a `NetworkPolicy` selects `app: ai` and its only ingress sources are `app: gateway`,
  `app: search-indexer`, `app: listing` and `app: prometheus`
- **VERIFIED BY**: `infra/gitops/tests/test_audit_wiring_manifests.py` `test_ai_renders_exactly_its_ingress_allow_list`

### Requirement: Local compose gives ai no database credentials

ai owns no database and has no database settings, so the root compose file SHALL NOT give it any `POSTGRES_*`,
`DATABASE_*` or `DB_*` variable, and in particular never the credentials of another service. Its only secret is
`AUTH_API_KEYS` (sha256 digests of API tokens), which defaults to the digests of the local placeholder tokens and can be
replaced through `AI_AUTH_API_KEYS`, documented in the root `.env.example`.

#### Scenario: The ai container does not hold database credentials

- **WHEN** the running `ai` container's environment is inspected
- **THEN** none of its variables starts with `POSTGRES_`, `DATABASE_` or `DB_`, and none holds `listing_svc` or `listing_pass`
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_compose_wiring.py` `test_ai_container_holds_no_database_credentials`

### Requirement: Every database service migrates through a PreSync Job running the service image

For each Go service that owns a Postgres database (`chat`, `verification`, `search`, `audit`, `notification`, `promotion`, `payment`, `engagement`, `listing`, `order`, `identity`, `referral`), `infra/gitops/chart` SHALL render, when `migrate.enabled` is true, one `batch/v1` Job named `<name>-migrate` with the Argo CD annotations `argocd.argoproj.io/hook: PreSync` and `argocd.argoproj.io/hook-delete-policy: BeforeHookCreation`, the same image as the Deployment, `args: ["migrate","up"]`, `backoffLimit` 2, `activeDeadlineSeconds` 600, `restartPolicy: Never`, no `sync-wave` annotation (default wave 0, later than the `-1` wave of the secret resources), `ENV` and the other keys of `global.env` from the environment file and `DATABASE_URL` from the service's Vault-synced Secret (`envFrom` `<name>-env`) when `secrets.enabled` is true, or from `env.DATABASE_URL` of the values (no `envFrom`) when it is false, and no volume. The Deployment container `args` SHALL never contain `migrate`. When the Job fails (a pod fails more than `backoffLimit` times or runs past `activeDeadlineSeconds`), the sync SHALL fail; for every rollout other than the first rollout of an outbox service the old pods SHALL keep running, and the first rollout of an outbox service follows the failure rule of the rollout requirement below. `migrate.enabled` SHALL default to false, so a chart render without it is byte-identical to the previous one. Services without a database (`gateway`, `analytics`, `search` indexer) SHALL render no migrate Job. The file `infra/gitops/services/<name>.yaml` of every database service SHALL set `migrate.enabled: true`.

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

- **WHEN** `infra/gitops/chart` is rendered for `order` with `migrate.enabled=true` and `secrets.enabled=true`
- **THEN** the ServiceAccount, SecretStore and ExternalSecret carry the hook `PreSync` with sync-wave `-1`, and the Job carries the hook `PreSync` and no `sync-wave` annotation (wave 0, later)
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_secret_resources_precede_migrate_job`

#### Scenario: A failing migrate Job is bounded and fails the sync

- **WHEN** `infra/gitops/chart` is rendered for `order` with `migrate.enabled=true`
- **THEN** the Job has `backoffLimit` 2, `activeDeadlineSeconds` 600, `restartPolicy: Never` and the hook `PreSync`, so a Job that fails three pod attempts or runs past 600 s fails the sync before the Deployment is applied
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_failure_bounds`

#### Scenario: The migrate Job renders without an ExternalSecret

- **WHEN** `infra/gitops/chart` is rendered for `order` with `migrate.enabled=true`, `secrets.enabled=false` and `--set env.DATABASE_URL=postgres://x/y`
- **THEN** the Job renders with `ENV` and `DATABASE_URL` `postgres://x/y` in `env`, no `envFrom`, and no ServiceAccount, SecretStore or ExternalSecret with a hook annotation is rendered
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_without_secrets`

#### Scenario: The Deployment never migrates at boot

- **WHEN** the Deployment of every database service is rendered against its baseline values with `migrate.enabled=true`
- **THEN** no container `args` or `command` of the Deployment contains `migrate`, and the only container running `migrate up` is the Job
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_deployment_never_runs_migrate`

#### Scenario: The Job takes no migrations from a mounted volume

- **WHEN** the rendered migrate Job of any service is inspected
- **THEN** it is rendered without `volumes` and without `volumeMounts`, so a missing migrations directory cannot fail it
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_has_no_volume`

### Requirement: Compose runs migrations with the service image and carries no removed flag

In `infra/compose/services.yaml`, every `<svc>-migrate` service of a Go service (`chat`, `verification`, `search`, `audit`, `notification`, `promotion`, `payment`, `engagement`, `listing`, `order`, `identity`, `referral`; every binary has `migrate up`) SHALL build and run that service's image with `command: ["migrate","up"]`, `ENV=local`, the service `DATABASE_URL` and `restart: "no"`, and SHALL NOT use the `migrate/migrate` image or mount `./<svc>/migrations`; the service SHALL `depends_on` it with `condition: service_completed_successfully`. Every Go service block, including the `analytics` ga4-relay, SHALL set `ENV=local`, and every one except `gateway` SHALL set `GRPC_REFLECTION_ENABLED=true` (`gateway` serves the public edge, where reflection stays off), and the ga4-relay block SHALL also set `GRPC_PORT=50059`. No Go service block SHALL contain any of the removed keys `DATABASE_ENABLED`, `KAFKA_ENABLED`, `OUTBOX_ENABLED`, `OUTBOX_MAX_ATTEMPTS`, `OUTBOX_CLAIM_LOCK_SECONDS`, `FEATURE_FLAGS_ENABLED`, `FEATURE_FLAGS_EVAL_TIMEOUT_MS`, `IDENTITY_CONSUMER_ENABLED`, `PAYMENT_SETTLEMENT_CONSUMER_ENABLED`, `ENGAGEMENT_OUTBOX_RELAY_INTERVAL`, `MOCK_PAYMENTS`, `EDGE_REFLECTION_ENABLED`, `GA4_EXPORT_SOURCE`, `GA4_RELAY_PROBE_PORT`, `UPSTREAM_CALL_TIMEOUT_SECONDS` or `HTTP_PORT` (`gateway`), and the file SHALL parse with `docker compose config -q`.

#### Scenario: A migrate service runs the service image

- **WHEN** `infra/compose/services.yaml` is parsed and the `order-migrate` block is read
- **THEN** its image is `agora-order:local`, its command is `migrate` and `up`, its environment is `ENV=local` and the `order` `DATABASE_URL`, and it has no volume; the same holds for `referral-migrate` (image `agora-referral:local`), and no `<svc>-migrate` block uses the `migrate/migrate` image
- **VERIFIED BY**: `tools/asdlc/tests/test_compose_deploy_go_sdk_v1.py` `test_migrate_services_run_service_image_order_referral_named_examples`, `test_migrate_services_run_service_image_environment_matches_service`, `test_migrate_services_run_service_image_no_golang_migrate_image_anywhere`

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

### Requirement: New secrets come from Vault, never from git

`LOG_KEY_FP_SECRET` SHALL reach every Kafka-consuming or event-relaying Go service from its Vault bag `svc/<name>/config` through the existing `<name>-env` Secret (`envFrom`), the `analytics` consumer SHALL read it through a new ExternalSecret of its own, and `platform/vault-config` SHALL seed a random local value when absent. No values file and no raw manifest SHALL contain a value of `LOG_KEY_FP_SECRET`, `GA4_API_SECRET`, `DATABASE_URL`, `REFRESH_TOKEN_HMAC_SECRET`, `STORAGE_ACCESS_KEY` or `STORAGE_SECRET_KEY`; the object storage keys of `verification` come from its Vault bag.

#### Scenario: The analytics consumer reads its secret through an ExternalSecret

- **WHEN** `platform/analytics` is built with kustomize
- **THEN** an `ExternalSecret` `analytics` reading `analytics/config` into Secret `analytics-env` is present and the consumer container takes `LOG_KEY_FP_SECRET` from it
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_analytics_consumer_has_external_secret`

#### Scenario: No literal secret is committed for a deployed environment

- **WHEN** the chart values, `services/`, `envs/` and the raw manifests of `analytics` and search-indexer are scanned for a non-empty literal value of those keys
- **THEN** none is found
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_no_literal_secret_in_committed_values`

#### Scenario: The Vault seed covers the new key and the analytics service

- **WHEN** `platform/vault-config/vault-config.yaml` is read
- **THEN** `SERVICES` contains `analytics` and the generic seed writes a `LOG_KEY_FP_SECRET` only when none exists
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_vault_seed_has_log_key_secret`

### Requirement: The first rollout of an outbox service never runs two relayers

The chart SHALL accept an opt-in `strategy` value that renders the Deployment `spec.strategy` verbatim and renders nothing when the value is empty. The rollout runbook `docs/runbooks/outbox-first-rollout.md` SHALL order the first rollout of `chat`, `payment`, `engagement`, `listing`, `order` and `identity` as: (1) disable Argo CD auto-sync and `selfHeal` for the Application (`argocd app set <app> --sync-policy none`) so that it cannot revert the scale-down (the ApplicationSet ignores differences in `syncPolicy`); (2) scale the old Deployment to 0 with `kubectl scale` and wait until no pod of it runs; (3) commit the image bump together with the one-line edit in `services/<svc>.yaml` `strategy: {type: Recreate}` and sync once, which runs the PreSync migrate Job (it requeues rows parked as `failed`) and then starts the new pods; (4) re-enable auto-sync and `selfHeal` and remove the `strategy` line in a follow-up commit. Published outbox rows SHALL be purged after 7 days by the service, with no deploy step.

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

### Requirement: Services refuse unsafe configuration in staging and production and an unrecognised ENV

When `ENV` is `staging`, `stage`, `prod` or `production` (any case; a strict environment), every Go service SHALL refuse to start with `GRPC_REFLECTION_ENABLED=true` and SHALL report the offending setting by name. An `ENV` outside `local`, `test` and the strict set SHALL fail the load with an error naming `ENV`. Per service, in a strict environment:
- `payment`, `verification`, `gateway` and the `analytics` consumer and ga4-relay SHALL refuse a non-empty `MOCK_DATA` before any other validation; local and test environments SHALL accept it.
- `identity` SHALL refuse the committed development signing key (by public-key fingerprint, whatever the `JWT_KID`), `JWT_KID=dev-2026` and `PASSWORD_RESET_EXPOSE_TOKEN=true`, an empty `KAFKA_BROKERS` and an empty `LOG_KEY_FP_SECRET`, reporting every refusal of one start together.
- `chat`, `notification`, `promotion`, `payment`, `engagement`, `listing` and `order` SHALL refuse an empty `KAFKA_BROKERS`; `chat`, `notification`, `payment`, `engagement`, `listing`, `order`, `search` (indexer) and the `analytics` consumer and ga4-relay SHALL refuse an empty `LOG_KEY_FP_SECRET`. `promotion` has no `LOG_KEY_FP_SECRET` requirement.
- `listing` SHALL refuse `STORAGE_ACCESS_KEY` or `STORAGE_SECRET_KEY` equal to `minioadmin`.
- `analytics` SHALL refuse an empty `GA4_API_SECRET`, `GA4_MEASUREMENT_ID` or `GA4_EXPORT_DATASET`.

In every `ENV`, including `local`, every Go service that uses Postgres SHALL refuse an empty `DATABASE_URL` or an unreachable database (no durable-storage switch and no in-memory mode). Every Go service SHALL refuse an empty address for each upstream it calls, per this table (a service not listed for an address does not read it):

| Address | Required by |
|---|---|
| `UPSTREAM_AUDIT_ADDR` | `verification`, `promotion`, `payment`, `engagement`, `listing`, `order`, `identity` |
| `UPSTREAM_ORDER_ADDR` | `payment`, `engagement` |
| `UPSTREAM_LISTING_ADDR` | `order`, `promotion`, `notification` |
| `UPSTREAM_PROMOTION_ADDR` | `order` |
| `UPSTREAM_IDENTITY_ADDR` | `order`, `notification` |
| `UPSTREAM_AI_ADDR` | `listing`, `search` indexer |

The `identity` session store is `identity`'s own Postgres tables, reached through `DATABASE_URL`; it is not a separate deploy setting and has no address key. `ENV` and `GRPC_PORT` SHALL have no default: an unset or empty value is refused in every `ENV`. Each refusal SHALL exit non-zero with a message naming the setting. In `local` and `test` the strict-only refusals SHALL not apply.

Deployed configuration SHALL never enable the refused settings: no values file, no raw manifest and no chart default SHALL set `GRPC_REFLECTION_ENABLED` or `MOCK_DATA`.

#### Scenario: Reflection is refused in every strict environment

- **WHEN** each Go service's config loads with `ENV` set to `staging`, `stage`, `prod` and `production` in turn and `GRPC_REFLECTION_ENABLED=true`
- **THEN** each load returns an error naming `GRPC_REFLECTION_ENABLED` and the service does not start
- **VERIFIED BY**: `contexts/messaging/chat/internal/config` `TestStrictEnvRefusesReflectionFirst`; `contexts/identity/verification/internal/config` `TestStrictEnvRefusesReflection`; `contexts/catalog/search/internal/config` `TestLoadRefusesReflectionInStrictEnv`; `contexts/audit/audit/internal/config` `TestStrictEnvRefusesReflectionBeforeValidation`; `contexts/messaging/notification/internal/config` `TestLoadRefusesReflectionInStrictEnv`; `contexts/growth/promotion/internal/config` `TestReflectionDefaultOffAndRefusedInStrictEnv`; `contexts/payment/payment/internal/config` `TestReflectionRefusedInStrictEnv`; `contexts/community/engagement/internal/config` `TestStrictEnvRefusesReflection`; `contexts/catalog/listing/internal/config` `TestStrictEnvRefusesUnsafeSettings`; `contexts/ordering/order/internal/config` `TestReflectionRefusedInStrictEnv`; `contexts/identity/identity/internal/config` `TestStrictEnvRefusesReflectionBeforeValidation`

#### Scenario: An unrecognised environment fails at load

- **WHEN** `gateway` and `engagement` load with `ENV=dev`, once with `GRPC_REFLECTION_ENABLED=true` and once with `GRPC_REFLECTION_ENABLED=false`
- **THEN** every load is refused with an error naming `ENV`
- **VERIFIED BY**: `edge/gateway/internal/config` `TestEnvOutsideBothSetsFailsAtLoad`; `contexts/community/engagement/internal/config` `TestUnrecognisedEnvFailsAtLoad`

#### Scenario: Local and test environments allow reflection

- **WHEN** `engagement` loads with `ENV=local` and again with `ENV=test`, each with `GRPC_REFLECTION_ENABLED=true`
- **THEN** both loads succeed and reflection is enabled
- **VERIFIED BY**: `contexts/community/engagement/internal/config` `TestLocalAndTestAllowReflection`; `contexts/catalog/listing/internal/config` `TestLocalEnvAcceptsDefaultsAndReflection`

#### Scenario: payment refuses mock payments in production

- **WHEN** the `payment` image is started with `ENV=production` and `MOCK_DATA=payment-provider`
- **THEN** the process exits non-zero and its log names `MOCK_DATA`
- **VERIFIED BY**: `contexts/payment/payment/internal/config/config_test.go` `TestMockDataRefusedBeforeValidation`; `contexts/payment/payment/internal/app/run_test.go` `TestMockPaymentRefusedWithoutMockData`; `contexts/payment/payment/internal/app/boot_exit_test.go` `TestServerBinaryExitsNonZeroNamingTheBadSetting`

#### Scenario: gateway refuses mock data in staging

- **WHEN** `gateway` loads with `ENV=staging` and a non-empty `MOCK_DATA`
- **THEN** the load is refused naming `MOCK_DATA` before any other validation
- **VERIFIED BY**: `edge/gateway/internal/config` `TestStrictEnvRefusesMockDataFirst`; `contexts/identity/verification/internal/config` `TestStrictEnvRefusesMockDataFirst`; `contexts/analytics/analytics/internal/config` `TestStrictEnvRefusesMockDataBeforeValidation`

#### Scenario: identity refuses the development signing key in production

- **WHEN** the `identity` image is started with `ENV=production` and the development signing key from the local compose file
- **THEN** the process exits non-zero and its log names the signing key
- **VERIFIED BY**: `contexts/identity/identity/internal/config/config_test.go` `TestStrictEnvRefusesDevSigningKey`; `contexts/identity/identity/internal/app/run_test.go` `TestRunRefusesDevSigningKeyBeforeConnecting`; `contexts/identity/identity/cmd/server/dev_signing_key_test.go` `TestServerExitsNonZeroOnDevSigningKey`

#### Scenario: identity refuses an exposed reset token in staging

- **WHEN** the `identity` image is started with `ENV=staging`, its own non-development signing key and `PASSWORD_RESET_EXPOSE_TOKEN=true`
- **THEN** the process exits non-zero and its log names `PASSWORD_RESET_EXPOSE_TOKEN`
- **VERIFIED BY**: `contexts/identity/identity/internal/config` `TestPasswordResetExposeTokenDefaultsOffAndRefusedInProd`; `e2e` `contexts/identity/identity/internal/config/config_test.go` `TestPasswordResetExposeTokenDefaultsOffAndRefusedInProd`

#### Scenario: Strict environments refuse missing brokers and log key secret

- **WHEN** `chat`, `notification`, `payment`, `engagement`, `listing` and `order` each load with a strict `ENV` and once with an empty `KAFKA_BROKERS` and once with an empty `LOG_KEY_FP_SECRET`
- **THEN** each of the twelve loads is refused naming the empty variable
- **VERIFIED BY**: `contexts/messaging/chat/internal/config` `TestStrictEnvRequiresKafkaBrokers`; `contexts/messaging/notification/internal/config` `TestLoadRequiresKafkaBrokersAndKeyFPSecretInStrictEnv`; `contexts/payment/payment/internal/config` `TestStrictEnvRequiresBrokersAuditAndKeySecret`; `contexts/community/engagement/internal/config` `TestStrictEnvRequiresBrokersAuditAndSecret`; `contexts/catalog/listing/internal/config` `TestStrictEnvRefusesUnsafeSettings`; `contexts/ordering/order/internal/config` `TestStrictEnvRequiresBrokersAndKeySecret`

#### Scenario: promotion and identity refuse an empty broker list in a strict environment

- **WHEN** `promotion` loads with a strict `ENV` and an empty `KAFKA_BROKERS`, and `identity` loads with a strict `ENV`, an empty `KAFKA_BROKERS` and an empty `LOG_KEY_FP_SECRET`
- **THEN** the `promotion` load is refused naming `KAFKA_BROKERS` and does not mention `LOG_KEY_FP_SECRET`, and the `identity` load is refused naming both variables in one error
- **VERIFIED BY**: `contexts/growth/promotion/internal/config` `TestStrictEnvRequiresKafkaBrokers`; `contexts/identity/identity/internal/config` `TestStrictEnvReportsAllRefusals`

#### Scenario: listing refuses default storage keys in a strict environment

- **WHEN** `listing` loads with a strict `ENV` and `STORAGE_ACCESS_KEY=minioadmin`, and again with `STORAGE_SECRET_KEY=minioadmin`
- **THEN** each load is refused naming the offending key, and the same values load with `ENV=local`
- **VERIFIED BY**: `contexts/catalog/listing/internal/config` `TestStrictEnvRefusesUnsafeSettings`, `TestLocalEnvAcceptsDefaultsAndReflection`

#### Scenario: Strict environment spellings match in any case

- **WHEN** `listing` loads with `ENV` set to `STAGING`, `Prod` and ` Production ` (surrounding spaces) in turn, each with `GRPC_REFLECTION_ENABLED=true`, and once more with `ENV=Local` and the same flag
- **THEN** the three strict loads are refused naming `GRPC_REFLECTION_ENABLED`, and the `Local` load is accepted
- **VERIFIED BY**: `contexts/catalog/listing/internal/config` `TestStrictEnvRefusesUnsafeSettings`; `contexts/community/engagement/internal/config` `TestLocalAndTestAllowReflection`

#### Scenario: ENV and GRPC_PORT have no default

- **WHEN** `gateway` loads with `ENV` unset and `audit` loads with `GRPC_PORT` unset, every other variable valid
- **THEN** the first load is refused naming `ENV` and the second naming `GRPC_PORT`, in `ENV=local` as well as in a strict `ENV` for the second
- **VERIFIED BY**: `edge/gateway/internal/config` `TestLoadRequiresEnv`; `contexts/audit/audit/internal/config` `TestLoadRequiresGRPCPort`

#### Scenario: analytics refuses missing GA4 credentials in a strict environment

- **WHEN** the `analytics` consumer loads with a strict `ENV` and an empty `GA4_API_SECRET`, then an empty `GA4_MEASUREMENT_ID`, then an empty `GA4_EXPORT_DATASET`
- **THEN** each load is refused naming the empty variable
- **VERIFIED BY**: `contexts/analytics/analytics/internal/config` `TestStrictEnvRequiresGA4Credentials`, `TestStrictEnvRequiresGA4ExportDataset`, `TestStrictEnvRequiresLogKeyFPSecret`, `TestStrictEnvRequiresKafkaBrokers`

#### Scenario: order refuses to start without a database in production

- **WHEN** the `order` image is started with `ENV=production` and no `DATABASE_URL`
- **THEN** the process exits non-zero and its log names `DATABASE_URL`
- **VERIFIED BY**: `contexts/ordering/order/internal/config/config_test.go` `TestLoadRefusesEmptyDatabaseURL`; `contexts/ordering/order/cmd/server/boot_exit_test.go` `TestServerExitsNonZeroWithoutDatabaseURL`

#### Scenario: search refuses in-memory storage in production

- **WHEN** the `search` image is started with `ENV=production` and `DATABASE_URL` empty
- **THEN** the process exits non-zero and its log names `DATABASE_URL`, because `search` has no durable-storage switch and no in-memory mode
- **VERIFIED BY**: `contexts/catalog/search/internal/config` `TestServerLoadRequiresDatabaseURL`; `e2e` `contexts/catalog/search/internal/config/config_test.go` `TestServerLoadRequiresDatabaseURL`

#### Scenario: search refuses to boot without a reachable database

- **WHEN** the `search` image is started with `ENV=production` and an unreachable `DATABASE_URL`
- **THEN** the process exits non-zero within the 5 s database open bound and its log names the database setting
- **VERIFIED BY**: `contexts/catalog/search/internal/app/server_test.go` `TestRunFailsOnUnreachableDatabase`; `contexts/catalog/search/internal/app/boot_exit_test.go` `TestServerExitsNonZeroWithoutDatabaseURL`

#### Scenario: A required upstream address is refused when empty in every environment

- **WHEN** `engagement` loads with `ENV=local`, and again with `ENV=production`, each with `UPSTREAM_ORDER_ADDR` empty and then with `UPSTREAM_AUDIT_ADDR` empty
- **THEN** all four loads are refused naming the empty address; `identity` and `verification` are covered for `UPSTREAM_AUDIT_ADDR` only
- **VERIFIED BY**: `contexts/community/engagement/internal/config` `TestLoadRefusesEmptyOrderAddr`, `TestLoadRefusesEmptyAuditAddr`; `contexts/identity/verification/internal/app` `TestRunRefusesEmptyAuditAddr`; `contexts/identity/identity/internal/config` `TestStrictEnvRequiresDependencyAddresses`

#### Scenario: Deployed manifests never enable reflection or mock data

- **WHEN** `services/`, `envs/`, the chart defaults and the raw manifests of `analytics` and search-indexer are scanned for `GRPC_REFLECTION_ENABLED` and `MOCK_DATA`
- **THEN** no file sets either key
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_no_deployed_manifest_sets_reflection_or_mock_data`; `e2e` `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_no_deployed_manifest_sets_reflection_or_mock_data`

### Requirement: referral migrates through a migrate up subcommand

The `referral` binary SHALL accept the subcommand `migrate up`, which applies the migrations embedded in the binary (SDK `pkg/migrate`) to the database named by `DATABASE_URL`, then exits 0 without starting a server, and exits non-zero with a message naming `DATABASE_URL` or the failing migration when the database is unreachable or a migration fails. Running the server SHALL NOT apply migrations at boot. Its compose `referral-migrate` service and its PreSync Job SHALL use the same shape as every other database service (see the two requirements above), so no Go service keeps a golang-migrate image job or a mounted `migrations/` directory.

#### Scenario: referral migrate up applies the embedded migrations

- **WHEN** `referral migrate up` runs against an empty Postgres database
- **THEN** the process exits 0, the referral tables and `share_links` exist, and a second run exits 0 and changes nothing
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestMigrateUpAppliesEmbeddedMigrations`, `TestMigrateUpIsIdempotent`

#### Scenario: migrate up fails on an unreachable database or an empty DATABASE_URL

- **WHEN** `referral migrate up` runs with an empty `DATABASE_URL`, and again with a `DATABASE_URL` naming a database that does not accept a connection within 5 s
- **THEN** both runs exit non-zero within 10 s and name `DATABASE_URL` in the message
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestMigrateUpRefusesEmptyDatabaseURL`, `TestMigrateUpFailsOnUnreachableDatabase`

#### Scenario: Server boot never migrates

- **WHEN** the `referral` server starts against an empty Postgres database with no prior `migrate up`
- **THEN** it creates no table, so the database schema stays empty until `migrate up` runs
- **VERIFIED BY**: `contexts/growth/referral/internal/app` `TestBootBinaryNeverMigrates`

#### Scenario: The migrate Job and compose job run the service image

- **WHEN** `infra/gitops/chart` is rendered for `referral` against its baseline, and `infra/compose/services.yaml` is parsed
- **THEN** it renders one PreSync Job with `args` `migrate` and `up`, `migrate.enabled` is `true` in its settings file, and `referral-migrate` uses the service image with `command: ["migrate","up"]` and no volume
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_migrate_job_only_for_database_services`; `tools/asdlc/tests/test_compose_deploy_go_sdk_v1.py` `test_migrate_services_run_service_image_order_referral_named_examples`

### Requirement: One settings file per service

The settings of a service deployed by `infra/gitops/chart` SHALL live in `infra/gitops/services/<svc>.yaml` and nowhere else. The ApplicationSet `marketplace-services` SHALL generate one local Application per file with a git files generator over `services/*.yaml`; `seller` and `admin` SHALL be excluded until they are deployed. No Application and no ApplicationSet SHALL carry inline chart values. Units deployed from raw manifests keep their own Application.

#### Scenario: The ApplicationSet serves every service file

- **WHEN** the files of `services/`, the ApplicationSets and the Applications of `infra/gitops/apps` are read
- **THEN** every file except the two excluded frontends yields an Application named after the service, and no `Application` renders `infra/gitops/chart`
- **VERIFIED BY**: `infra/gitops/tests/test_service_layout.py` `test_the_applicationset_serves_every_service_file`

#### Scenario: No ApplicationSet carries inline values

- **WHEN** the Helm sources of the local, staging and e2e preview ApplicationSets are read
- **THEN** none has `values`, `valuesObject` or `parameters`, each lists `services/<svc>.yaml`, and every listed file that is not written per preview exists
- **VERIFIED BY**: `infra/gitops/tests/test_service_layout.py` `test_no_applicationset_carries_inline_values_or_a_missing_file`

#### Scenario: Every Go unit is deployed or named as left out

- **WHEN** the Go units of `units.yaml` are compared with `services/`
- **THEN** each one has a file and is served by the ApplicationSet, except `analytics` (raw manifests) and `eval` (not in the cluster)
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_every_go_unit_is_deployed_or_named_as_left_out`

### Requirement: The environment file carries what differs per environment

`envs/local.yaml`, `envs/e2e.yaml` and `envs/staging/values.yaml` SHALL carry the registry, the image tags, the policy switches and `global.env` (`ENV` and `KAFKA_BROKERS`). The chart SHALL render `global.env` in the container and in the migrate Job, SHALL let `env` of the service override it, and SHALL compose the image as `<global.registry>/<name>:<images.<name>>` unless the service sets `image.repo`. No file of `services/` SHALL set `ENV` or `KAFKA_BROKERS`. Staging SHALL consist of `gateway` and `buyer` on the local kind cluster only; there is no prod overlay.

#### Scenario: Registry, tag and environment come from the environment file

- **WHEN** `infra/gitops/chart` is rendered for every deployed service with the value files of its ApplicationSet
- **THEN** the image of the container and of the migrate Job is the registry and tag of the environment file, and both have every key of its `global.env`
- **VERIFIED BY**: `infra/gitops/tests/test_service_layout.py` `test_registry_tag_and_env_come_from_the_environment_file`

#### Scenario: A service value overrides the shared environment

- **WHEN** `order` is rendered with its own `env.KAFKA_BROKERS`
- **THEN** the container and the migrate Job have the value of the service, once
- **VERIFIED BY**: `infra/gitops/tests/test_service_layout.py` `test_a_service_value_overrides_the_shared_env_in_the_job_and_the_container`

#### Scenario: Every Go service renders its environment

- **WHEN** `infra/gitops/chart` is rendered for each Go service locally, and for `gateway` with the staging value files
- **THEN** the container and the migrate Job have `ENV` "local" and "staging" respectively
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_every_go_service_renders_the_env_of_its_environment`

#### Scenario: ENV is set by the environment file only

- **WHEN** the files of `services/` and `envs/` are read
- **THEN** no service file sets `ENV` or `KAFKA_BROKERS`, exactly one file of each environment sets `ENV`, and the check fails naming a service that sets its own
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_env_comes_from_the_environment_file_only`

### Requirement: Code, compose and cluster settings agree

Every setting that the code of a chart service requires, and every key its compose service sets to something other than the code default, SHALL reach the cluster from `services/<svc>.yaml`, `global.env`, the Vault keys of the service or its image, or SHALL be named with a reason in `infra/gitops/tests/local-only-keys.yaml`. A key on that list (the first-admin seed, mock adapters, reflection, raised local limits) SHALL be in no manifest. A service file SHALL NOT repeat a code default, except upstream addresses and the observability URLs of the gateway, and SHALL NOT hold a secret.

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
- **THEN** none sets a database URL, a signing or HMAC key, an API key or an object storage credential
- **VERIFIED BY**: `infra/gitops/tests/test_config_agreement.py` `test_secrets_come_from_vault_not_from_values`

#### Scenario: Compose and the cluster create the same topics

- **WHEN** the topics created by `redpanda-init` in compose and in `platform/infra/redpanda.yaml` are compared
- **THEN** the two sets are equal
- **VERIFIED BY**: `infra/gitops/tests/test_config_agreement.py` `test_compose_and_the_cluster_create_the_same_topics`

#### Scenario: The database list equals the services with migrations

- **WHEN** `SERVICES` of `platform/postgres/postgres.yaml` is compared with the Go services that hold SQL migrations
- **THEN** the two lists are equal
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_database_services_equal_the_postgres_seed`

### Requirement: Network policies admit every declared caller

The `networkPolicy.allowFrom` of each service SHALL contain every caller that `calls` in `units.yaml` declares for it, by pod label; a caller in another namespace cannot be admitted by a pod label and is left out. A called service without a policy SHALL be one with a public ingress. `networkPolicy.enabled` in the environment file SHALL switch the policies on or off; it is off locally (ADR-0010) and in previews, and ai turns its own policy on locally.

#### Scenario: A declared caller that a policy misses is flagged

- **WHEN** the callers of each service in `units.yaml` are compared with its `allowFrom`
- **THEN** none is missing, and the check fails naming the service and the caller otherwise
- **VERIFIED BY**: `infra/gitops/tests/test_audit_wiring_manifests.py` `test_every_declared_caller_is_admitted`

#### Scenario: The environment switches the policies

- **WHEN** each service is rendered with `networkPolicy.enabled=true` and again with `envs/e2e.yaml`
- **THEN** the first render has one policy that admits exactly `allowFrom`, and the second has none
- **VERIFIED BY**: `infra/gitops/tests/test_audit_wiring_manifests.py` `test_the_environment_switch_turns_the_policies_on_and_off`

### Requirement: Progressive delivery runs in the staging overlay

Canary delivery SHALL be enabled for `gateway` in `envs/staging/gateway.yaml` only; every other render SHALL be a plain `Deployment` without an `AnalysisTemplate`. The Argo Rollouts controller SHALL be an ArgoCD `Application` with its CRDs installed, at an earlier sync wave than the two ApplicationSets in `infra/gitops/apps`, which SHALL carry their wave in their own metadata.

#### Scenario: Only the staging gateway is a Rollout

- **WHEN** every deployed service is rendered locally, and `gateway` and `buyer` with the staging value files
- **THEN** `gateway` in staging is a `Rollout` with one `AnalysisTemplate`, every other render is a `Deployment` with none, and a `Rollout` anywhere else fails the check
- **VERIFIED BY**: `infra/gitops/tests/test_service_layout.py` `test_only_the_staging_gateway_is_a_rollout`

#### Scenario: The Rollouts controller is declared before the services

- **WHEN** `infra/gitops/apps/argo-rollouts.yaml` and the two ApplicationSets are read
- **THEN** the controller Application installs the CRDs and its sync wave is lower than the wave in the metadata of each ApplicationSet
- **VERIFIED BY**: `infra/gitops/tests/test_service_layout.py` `test_the_rollouts_controller_is_declared_before_the_services`

### Requirement: Raw manifests set ENV and gRPC probes

`platform/analytics/consumer.yaml`, `platform/analytics/ga4-relay.yaml` and `platform/search-indexer/indexer.yaml` SHALL set `ENV` to `local`, because `ENV` has no default. The `analytics` consumer and relay SHALL set `GRPC_PORT` to `50059` and SHALL use `grpc` readiness and `grpc` liveness on it, liveness with service `liveness`; the search indexer SHALL set `GRPC_PORT` to `50052` and SHALL use the same two probes on it; the relay SHALL expose no port 8085 and no `httpGet` probe. No raw manifest SHALL set `MOCK_DATA`, `GRPC_REFLECTION_ENABLED`, `KAFKA_ENABLED` or `GA4_EXPORT_SOURCE`.

#### Scenario: The raw manifest bases boot locally with ENV and GRPC_PORT

- **WHEN** `kustomize build` renders the base of `platform/analytics` and of `platform/search-indexer`
- **THEN** the analytics consumer and the ga4-relay have `ENV` "local" and `GRPC_PORT` "50059", and the indexer has `ENV` "local" and `GRPC_PORT` "50052"; a missing value fails the check
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_raw_manifest_bases_set_local_env_and_grpc_port`

#### Scenario: The relay is probed over gRPC

- **WHEN** `ga4-relay.yaml` is parsed
- **THEN** the relay container sets `GRPC_PORT` "50059", has gRPC readiness and liveness probes on 50059 with only liveness naming `liveness`, a `grpc` container port, and no `httpGet` probe, no port 8085 and no `GA4_RELAY_PROBE_PORT`
- **VERIFIED BY**: `infra/gitops/tests/test_ga4_relay_manifests.py` `test_relay_probes_are_grpc`; `e2e/scripts/tests/test_gitops_ga4.py`

#### Scenario: The indexer is probed over gRPC
- **WHEN** `kustomize build` renders `platform/search-indexer`
- **THEN** the indexer container has one port `grpc` 50052 and gRPC readiness and liveness probes on it, and only liveness names the service `liveness`
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_the_indexer_is_probed_over_grpc`

### Requirement: Service files carry no removed flag and set probes and ports

Each `services/<svc>.yaml` of a Go service SHALL carry none of the removed keys listed for compose, SHALL set `probes.livenessService: liveness`, and SHALL make `GRPC_PORT` available to the container (from the image, or from `env.GRPC_PORT` where the image does not set it: `chat`, `listing`, `gateway`). `promotion` SHALL set `FLIPT_ADDR` and its upstream addresses and SHALL NOT set `FEATURE_FLAGS_ENABLED`. A service that overrides an outbox duration SHALL use the unit-suffix-free key (`OUTBOX_CLAIM_LOCK`, `OUTBOX_POLL_INTERVAL`). `UPSTREAM_CALL_TIMEOUT_SECONDS` SHALL appear nowhere.

#### Scenario: No values file carries a removed key

- **WHEN** every file of `services/` and `envs/` and the raw manifests of `analytics` and search-indexer are scanned for the removed keys
- **THEN** no file contains one of them, and the check fails naming the file and the key otherwise
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_no_removed_key_in_gitops`

#### Scenario: The promotion kill-switch is live in every cluster

- **WHEN** `infra/gitops/chart` is rendered for `promotion` with its value files
- **THEN** the render has no `FEATURE_FLAGS_ENABLED` and has `FLIPT_ADDR`, `KAFKA_BROKERS`, `UPSTREAM_LISTING_ADDR` and `UPSTREAM_AUDIT_ADDR`
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_promotion_kill_switch_live_and_upstreams_set`

#### Scenario: A required upstream address is set in every rendered environment

- **WHEN** `infra/gitops/chart` is rendered for every Go service in each environment that deploys it, and `kustomize build` renders the search-indexer
- **THEN** every address variable that `calls` in `units.yaml` declares for the service names the called service, and the indexer has a literal `UPSTREAM_AI_ADDR`
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_required_upstream_addresses_set_in_every_env`

#### Scenario: The domain service gets its container port

- **WHEN** `infra/gitops/chart` is rendered for `listing` and `gateway` against their baselines
- **THEN** the container env has `GRPC_PORT` "50051" and "8080" respectively
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_grpc_port_in_container_env`

### Requirement: Dead-letter topics keep records for seven days

`infra/gitops/platform/infra/redpanda.yaml` SHALL create `analytics.events.dlq`, `listing.events.analytics.dlq`, `identity.events.dlq` and `identity.events.referral.dlq` with `retention.ms=604800000` (7 days), applied on create and by an alter so that an existing topic converges. The local compose `redpanda-init` creates the same four topics with the broker default retention; no retention is set locally because the local stack is disposable.

#### Scenario: The dead-letter topics have a seven-day retention

- **WHEN** `infra/gitops/platform/infra/redpanda.yaml` is read
- **THEN** `analytics.events.dlq`, `listing.events.analytics.dlq`, `identity.events.dlq` and `identity.events.referral.dlq` are each created with `retention.ms=604800000` and altered to the same value
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_dlq_topics_have_seven_day_retention`

#### Scenario: A dead-letter topic without retention is rejected

- **WHEN** every topic in the dead-letter loop of `infra/gitops/platform/infra/redpanda.yaml` is checked for a `retention.ms` setting
- **THEN** the check fails naming any of the four topics that has none, and passes when all four carry `604800000`
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_dlq_topics_have_seven_day_retention`

### Requirement: A plain compose up is complete on its own

`docker compose up -d --build` with no other flag SHALL start the whole platform. Every `:local` image that a service without a profile uses SHALL be built by a service without a profile, and such a service SHALL depend only on services without a profile. Kafka UI, Jaeger, Prometheus, Grafana and the OTel collector SHALL run only with the profile `observability`, and the Langfuse services only with the profile `langfuse`.

#### Scenario: A plain up needs no profile service

- **WHEN** the services without a profile are read from the compose files
- **THEN** each `:local` image has a builder among them, none depends on a service with a profile, and no observability or Langfuse service is among them
- **VERIFIED BY**: `tools/asdlc/tests/test_compose_lint.py` `test_a_plain_up_is_complete_on_its_own`; `tools/asdlc/tests/test_compose_lint.py` `test_a_plain_up_starts_no_observability_or_langfuse_service`

### Requirement: Compose services publish distinct host ports

`tools/asdlc/repo_doctor.py`, which the local gate runs, SHALL fail when two services of the compose files, their profiles and the e2e overlays publish the same host port and protocol. An overlay MAY repeat a port of the service it changes.

#### Scenario: A host port published twice fails the gate

- **WHEN** Grafana publishes the host port of the seller app, in the base files or in an overlay
- **THEN** `repo_doctor.py` exits non-zero and names the port and both services
- **VERIFIED BY**: `tools/asdlc/tests/test_repo_doctor.py` `test_a_host_port_published_twice_fails_the_doctor`

### Requirement: The local topics have one list

`infra/compose/topics.txt` SHALL list every Kafka topic, one per line, sorted and without duplicates. `redpanda-init` SHALL mount the file and create its topics.

#### Scenario: The topic job reads the topic list

- **WHEN** the `redpanda-init` service and `topics.txt` are read
- **THEN** the service mounts the file and creates the topics in it, and the test fails when the list is not sorted, has a duplicate or holds an invalid name
- **VERIFIED BY**: `tools/asdlc/tests/test_compose_lint.py` `test_the_topic_job_creates_the_topics_of_the_mounted_file`

### Requirement: Compose repeats no code default of a Go service

A Go service in `infra/compose/services.yaml` SHALL NOT set a key to its code default. `UPSTREAM_*`, the observability URLs of `gateway` and values that a host variable can override are exempt.

#### Scenario: A repeated default fails the test

- **WHEN** the environment of each Go service is compared with the defaults in its code
- **THEN** no key outside the exemptions equals its default
- **VERIFIED BY**: `infra/gitops/tests/test_config_agreement.py` `test_no_compose_value_of_a_go_service_repeats_a_code_default`

### Requirement: The e2e stack runs one standing overlay

`e2e/compose/standing.yaml` SHALL hold the settings the whole e2e suite needs, with `RAG_ENABLED=false`, and `agora_env.py` SHALL apply it to every compose environment. A Kubernetes preview SHALL use `e2e/compose/preview.yaml` instead, which SHALL NOT set a value that names a service the preview does not deploy. An overlay of one scenario group SHALL NOT repeat a standing value.

#### Scenario: Every environment uses the standing overlay

- **WHEN** `agora_env.py` picks the overlays of a new environment
- **THEN** it picks `standing.yaml`, and the test fails when another overlay repeats a value of that file
- **VERIFIED BY**: `tools/asdlc/tests/test_agora_env.py` `test_every_env_runs_the_standing_overlay`; `tools/asdlc/tests/test_compose_lint.py` `test_no_scenario_overlay_repeats_the_standing_settings`

#### Scenario: A preview does not depend on the fakes

- **WHEN** `agora_env.py preview up` writes the chart values
- **THEN** ai keeps the mock chat backend, the short timers are set, and the test fails when an overlay value names a service that is not deployed
- **VERIFIED BY**: `tools/asdlc/tests/test_agora_env.py` `test_a_preview_gets_no_setting_that_needs_a_service_it_does_not_deploy`
