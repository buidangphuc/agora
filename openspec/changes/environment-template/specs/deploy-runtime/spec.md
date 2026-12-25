## ADDED Requirements

### Requirement: Postgres of the cluster keeps its data

The Postgres of an environment SHALL keep its data on a claim in its namespace, and SHALL be recreated instead of rolled, because two servers must not share one data folder.

#### Scenario: Postgres data is not lost with its pod

- **WHEN** the manifest of Postgres is read
- **THEN** the data folder is on a claim of the same manifest and not on a volume of the pod, and the strategy is `Recreate`
- **VERIFIED BY**: `infra/gitops/tests/test_stores_chart.py` `test_postgres_keeps_its_data_on_a_claim`

## MODIFIED Requirements

### Requirement: Every database service migrates through a PreSync Job of its own

For each chart service with a database, `infra/gitops/chart` SHALL render one Job `<name>-migrate` when `migrate.enabled` is true: hook `PreSync`, delete policy
`BeforeHookCreation`, `backoffLimit` 2, `activeDeadlineSeconds` 600, `restartPolicy: Never` and no volume. It SHALL run the image in `migrate.image` with the
name of the service as its only argument, after an init container has waited until Postgres answers, read `DATABASE_URL` from the Secret `<name>-migrate`, and run as the ServiceAccount `<name>-migrate` without a mounted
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
- **WHEN** the steps of `make -C infra/cluster cluster-up` are read
- **THEN** the script that creates the Secrets runs for every environment before the ApplicationSets are applied
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_the_secrets_exist_before_the_first_sync`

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

#### Scenario: The migrate Job waits for the database

- **WHEN** the Job of every database service is rendered
- **THEN** its only init container asks Postgres of the own namespace until it answers, reads no Secret, and does not run as root
- **VERIFIED BY**: `infra/gitops/tests/test_chart_render.py` `test_the_migrate_job_waits_for_the_database`

### Requirement: One settings file per service

The settings of a service deployed by `infra/gitops/chart` SHALL live in `infra/gitops/services/<svc>.yaml`, and what one environment changes SHALL live in the files of that environment. The ApplicationSets of the environments and of the previews SHALL read both. No ApplicationSet SHALL carry inline chart values; the ApplicationSet of the environments passes the image tags of the release and `running` as parameters. Units with raw manifests have no settings file.

#### Scenario: The ApplicationSet serves every service file

- **WHEN** the files of `services/` and of `envs/dev/services/` are read, and each service is rendered with the value files of its ApplicationSets
- **THEN** every file holds the name of its service and renders one `Deployment` for a preview, and every service of `dev` has a file in `services/`
- **VERIFIED BY**: `infra/gitops/tests/test_service_layout.py` `test_the_applicationset_serves_every_service_file`

#### Scenario: No ApplicationSet carries inline values

- **WHEN** the Helm sources of the environment and preview ApplicationSets are read
- **THEN** none has `values` or `valuesObject`, the only parameters are the image tag, `migrate.tag` and `running` in an environment, each lists `services/<svc>.yaml`, and every listed file that is not written per preview exists
- **VERIFIED BY**: `infra/gitops/tests/test_service_layout.py` `test_no_applicationset_carries_inline_values_or_a_missing_file`

#### Scenario: Every Go unit is deployed or named as left out

- **WHEN** the Go units of `units.yaml` are compared with `services/`
- **THEN** each one has a file, except `analytics` (raw manifests) and `eval` (not in the cluster)
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_every_go_unit_is_deployed_or_named_as_left_out`

### Requirement: The environment file carries what differs per environment

`envs/common.yaml` SHALL carry what all environments share: the registry, the policy switches and `KAFKA_BROKERS`. `envs/<env>/values.yaml` SHALL set `ENV`. `envs/e2e.yaml` SHALL carry all of these for the previews. The image tags SHALL come from the release file in an environment and from the file of the preview. The chart SHALL render `global.env` in the container and in the migrate Job, SHALL let `env` of the service override it, and SHALL compose the image as `<global.registry>/agora-<name>:<images.agora-<name>>` unless the service sets `image.repo`. No file of `services/` SHALL set `ENV` or `KAFKA_BROKERS`.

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

Every setting that the code of a chart service requires, and every key its compose service sets to something other than the code default, SHALL reach the cluster from `services/<svc>.yaml`, `global.env`, the keys that `secrets.keys` of the service names, or its image, or SHALL be named with a reason in `infra/gitops/tests/local-only-keys.yaml`. A key on that list (the first-admin seed, mock adapters, reflection, raised local limits) SHALL be in no service file. `envs/dev` MAY name the keys of the first-admin seed in `secrets.extraKeys`, so that their values are generated in the Secret; no manifest SHALL hold a value of them. A service file SHALL NOT repeat a code default, except upstream addresses and the observability URLs of the gateway, and SHALL NOT hold a secret.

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
