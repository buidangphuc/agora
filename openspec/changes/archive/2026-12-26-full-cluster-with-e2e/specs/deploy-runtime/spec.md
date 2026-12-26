## ADDED Requirements

### Requirement: A service can have a worker and a volume

The chart SHALL render one more Deployment for each entry of `workers`, from the image and Secret of the service, and a claim for `volume`. The settings that a worker requires SHALL be checked like those of its service. Without both values the output SHALL not change.

#### Scenario: A worker runs beside its service

- **WHEN** a service has a workers entry with a name, command and env
- **THEN** one more Deployment is rendered from the same image and Secret with the merged env, and no Service or Ingress
- **VERIFIED BY**: `infra/gitops/tests/test_chart_render.py` `test_a_worker_is_one_more_deployment_of_the_same_image`

#### Scenario: A worker of a switched-off service

- **WHEN** running is false
- **THEN** the service and its worker both have 0 replicas
- **VERIFIED BY**: `infra/gitops/tests/test_chart_render.py` `test_a_worker_of_a_service_that_does_not_run_has_no_pod`

#### Scenario: A service with a volume

- **WHEN** volume has a path and a size
- **THEN** the claim <name>-data exists, only the service mounts it, and the strategy is Recreate
- **VERIFIED BY**: `infra/gitops/tests/test_chart_render.py` `test_a_volume_is_a_claim_that_one_pod_at_a_time_mounts`

#### Scenario: The indexer runs beside search

- **WHEN** search is rendered for dev
- **THEN** a second Deployment search-indexer runs /indexer with the address of ai
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_the_indexer_runs_beside_search_with_its_settings`

#### Scenario: Analytics keeps its data

- **WHEN** analytics is rendered for dev
- **THEN** it has the claim analytics-data mounted at /data
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_analytics_keeps_its_warehouse_on_a_claim`

#### Scenario: Settings of a worker

- **WHEN** search-indexer runs in staging without UPSTREAM_AI_ADDR
- **THEN** the missing key is named, and it is accepted when the worker's own env gives it
- **VERIFIED BY**: `infra/gitops/tests/test_config_agreement.py` `test_the_settings_of_a_worker_are_checked_with_its_own_env`

#### Scenario: Strict mode refuses a default

- **WHEN** listing, notification or analytics is checked for a strict and for a local environment
- **THEN** the storage keys, BUYER_APP_URL and the GA4 keys are required only in the strict one
- **VERIFIED BY**: `infra/gitops/tests/test_config_agreement.py` `test_the_scan_knows_what_only_the_strict_mode_refuses`
