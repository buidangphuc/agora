## MODIFIED Requirements

### Requirement: Code, compose and cluster settings agree

Every setting that the code of a chart service requires, and every key its compose service sets to something other than the code default, SHALL reach the cluster from `services/<svc>.yaml`, `global.env`, the keys that `secrets.keys` of the service names, or its image, or SHALL be named with a reason in `infra/gitops/tests/local-only-keys.yaml`. A key on that list (the first-admin seed, mock adapters, reflection, raised local limits) SHALL be in no service file. An environment MAY set such a key in its own folder, but not a mock adapter or reflection in `staging`. It MAY name the keys of the first-admin seed in `secrets.extraKeys`, so that their values are generated in the Secret; no manifest SHALL hold a value of them. A service file SHALL NOT repeat a code default, except upstream addresses and the observability URLs of the gateway, and SHALL NOT hold a secret.

#### Scenario: A required key that no manifest sets is flagged

- **WHEN** the settings of each service in code and compose are compared with the keys that reach its pod
- **THEN** no key is missing unless the local-only list names it, and the check fails naming the service and the key otherwise
- **VERIFIED BY**: `infra/gitops/tests/test_config_agreement.py` `test_every_required_and_compose_key_reaches_the_cluster_or_is_local_only`, `test_the_scan_finds_the_known_required_keys`

#### Scenario: A local-only key in a manifest is flagged

- **WHEN** the local-only list is compared with the keys that the shared service files, `envs/common.yaml` and the images give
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
