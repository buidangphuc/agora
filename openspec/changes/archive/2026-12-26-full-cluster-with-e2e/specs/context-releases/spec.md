## ADDED Requirements

### Requirement: An environment runs every service of the shop

Each environment SHALL run every chart service of `units.yaml` with OpenSearch, MinIO, Valkey and Flipt beside Postgres and Redpanda. Machine learning, evaluation and monitoring stay out. Every store SHALL keep its data on a claim, have one writer and a memory limit. Credentials of a store SHALL be generated once and shared only with the services that read it.
All public addresses, build addresses, CORS origins and links SHALL name the https hosts of the same environment; uploads go to `storage.<env>.localtest.me`.

#### Scenario: Public storage host

- **WHEN** the stores of an environment include MinIO
- **THEN** one https Ingress `storage.<env>.localtest.me` with a 12m body size points to minio:9000, and it writes no access log, because its addresses hold signatures
- **VERIFIED BY**: `infra/gitops/tests/test_stores_chart.py` `test_only_minio_has_a_public_host_and_it_is_the_one_of_the_namespace`

#### Scenario: Stores are safe on a claim and bounded

- **WHEN** opensearch, minio, valkey or flipt is rendered
- **THEN** each has one claim, strategy Recreate, a ready probe and a memory limit
- **VERIFIED BY**: `infra/gitops/tests/test_stores_chart.py` `test_every_store_has_one_writer_a_ready_probe_and_a_memory_limit`

#### Scenario: MinIO buckets

- **WHEN** the init Job runs
- **THEN** an object of listing-images can be read without a login but the bucket cannot be listed, and kyc-documents is private and encrypted
- **VERIFIED BY**: `infra/gitops/tests/test_stores_chart.py` `test_minio_has_the_buckets_of_compose`

#### Scenario: No fixed MinIO login

- **WHEN** MinIO and its init Job start
- **THEN** both read Secret minio-credentials and the manifest holds no minioadmin
- **VERIFIED BY**: `infra/gitops/tests/test_stores_chart.py` `test_minio_takes_its_credentials_from_the_secret`

#### Scenario: Shared storage credentials

- **WHEN** env-secrets.sh runs twice for an environment with MinIO
- **THEN** STORAGE_ACCESS_KEY and STORAGE_SECRET_KEY equal the MinIO login, the other new keys are generated, nothing is printed and the second run changes nothing
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_the_services_and_minio_share_the_generated_credentials`

#### Scenario: Environment without MinIO

- **WHEN** stores.yaml does not list MinIO
- **THEN** no minio-credentials Secret is made, and a service that asks for STORAGE_* is refused by name
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_an_environment_without_minio_gets_no_credentials_for_it`

#### Scenario: Preview MinIO

- **WHEN** db-secrets.sh runs for an e2e-* namespace
- **THEN** minio-credentials holds the login of compose and a generated KMS key; an agora-* namespace gets none from this script
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_the_minio_of_a_preview_has_the_credentials_of_compose`

#### Scenario: Ingress snippets are installed

- **WHEN** bootstrap.sh runs twice
- **THEN** both runs apply the same manifest, with the snippet ConfigMap and the --default-ssl-certificate argument
- **VERIFIED BY**: `infra/gitops/tests/test_handoff_log_redaction_manifests.py` `test_the_controller_gets_the_snippets_in_the_same_apply`

#### Scenario: Search without the model server

- **WHEN** search is rendered for dev
- **THEN** hybrid search is off and the reranker is not turned on
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_search_runs_without_the_model_server`

#### Scenario: Mock data only for payment

- **WHEN** the committed settings are read
- **THEN** only the payment files of dev and staging name MOCK_DATA, with the value payment-provider
- **VERIFIED BY**: `infra/gitops/tests/test_deploy_go_sdk_v1_manifests.py` `test_no_deployed_manifest_sets_reflection_or_mock_data`

#### Scenario: Public https hosts agree

- **WHEN** apps, gateway, notification, listing and verification are rendered for dev and staging
- **THEN** build addresses, CORS origins, cookie setting, mail link and storage addresses all name the https hosts of the same environment
- **VERIFIED BY**: `infra/gitops/tests/test_frontend_cookie_secure_manifests.py` `test_every_address_is_the_https_host_of_its_environment`

#### Scenario: Hand-over between apps

- **WHEN** buyer and seller are rendered for dev and staging
- **THEN** each pod knows its own https origin, which the hand-over compares with the Origin header
- **VERIFIED BY**: `infra/gitops/tests/test_frontend_cookie_secure_manifests.py` `test_the_hand_over_accepts_the_origin_of_its_own_host`

## MODIFIED Requirements

### Requirement: Staging is the second environment

`staging` SHALL run the stores and the services of `dev`, in the namespace `agora-staging`, with `ENV` `staging`, its own hosts under `staging.localtest.me` and its own generated Secrets.
It SHALL have no mock data, except `payment`, which runs with `ENV` `test` and the mock payment provider, because the strict mode refuses it and no real provider exists. Its first state SHALL be off. It SHALL have the gateway limits and the short time windows of the e2e stack on compose, so that e2e can run there; `dev` keeps the defaults. The stores of every environment SHALL keep their data on claims.
No pod of an environment SHALL be able to use a Secret of another one.

#### Scenario: Staging is strict

- **WHEN** the services of `staging` are rendered
- **THEN** they are those of `dev`, every container and Job except those of `payment` has `ENV` `staging` and no mock data, none has reflection or a value of the seed, and the first state is off
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_staging_is_strict_and_has_no_mock_data`

#### Scenario: The stores of an environment keep their data on claims

- **WHEN** the stores of each environment are rendered
- **THEN** each one mounts a claim of its own manifest, and none keeps data in a volume of the pod
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_the_stores_of_an_environment_keep_their_data_on_claims`

#### Scenario: A pod uses only Secrets of its own environment

- **WHEN** the services and stores of every environment are rendered, and the Secrets of every environment are generated
- **THEN** every Secret that a pod names is one of its own namespace, no object is in another namespace, and no object grants rights on the cluster
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_a_pod_uses_only_secrets_of_its_own_environment`

#### Scenario: Staging shares no secret with dev

- **WHEN** the secrets script runs for `dev` and for `staging`
- **THEN** no value of `staging` equals a value of `dev` except the switch `SEED_ADMIN_ENABLED`, so the admin of `staging` has a password of its own
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_staging_shares_no_secret_with_dev`

#### Scenario: Staging is never released automatically

- **WHEN** a `ci.yaml` says `auto` for `staging`, or an automatic run is started for it
- **THEN** both are refused, and nothing is released
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_staging_is_never_released_automatically`

#### Scenario: Staging has the limits and windows of the e2e

- **WHEN** the services of `staging` and of `dev` are rendered
- **THEN** in `staging` the rate limits equal those of compose and the windows of identity, listing, order, payment and the search indexer those of `e2e/compose/standing.yaml`, and `dev` keeps the defaults of the code
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_staging_has_the_limits_and_windows_of_the_e2e`

### Requirement: Staging gets the build that is healthy in dev

One table in `tools/devenv/deploy.py` SHALL say which environment gets its releases from which one: `staging` from `dev`. There, `deploy.py <env> <context>...` SHALL take the newest healthy release of each
context in the source and write its commit, its `configRevision`, and the images that the CI built for this environment together with the ones that run in the source. A promotion without such a build SHALL be refused. It SHALL test nothing, build nothing and publish no settings, so that a setting changed on `main` changes nothing until the context
is released in the source again. The settings and Secrets that the promoted commit requires SHALL be checked before anything is written, and a refusal for a setting SHALL name that commit and the release in the source that is needed first.
While a rollback in the source is not healthy, the version it left SHALL NOT be promoted. The release SHALL be `pending`, then `healthy` after its e2e (`release-e2e`), or the last
healthy releases SHALL come back as one commit, in which a context that was never healthy there loses its release file. `platform` SHALL be released from `main`, in a call of its own.

#### Scenario: A promotion copies the healthy release of dev

- **WHEN** a context is released to `staging`
- **THEN** its release file gets the commit, settings revision, and the images of the same build as in `dev`, first `pending` and then `healthy`; nothing is tested or built, and no other release file changes
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_promotion_copies_the_healthy_release_of_dev`

#### Scenario: Only a release that got healthy in dev is promoted

- **WHEN** the newest release in `dev` is `pending`, or a context has no healthy release there
- **THEN** the newest healthy one is promoted in the first case, and the call is refused with the names of the contexts in the second
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_only_a_release_that_got_healthy_in_dev_is_promoted`

#### Scenario: A version that dev rolled away from is not promoted

- **WHEN** a rollback in `dev` did not get healthy, also when a later release there was cut off
- **THEN** a promotion is refused and names the release in `dev` that is needed; after a restore that did not get healthy, the healthy release it restores is still promoted
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_version_that_dev_rolled_away_from_is_not_promoted`

#### Scenario: A promotion uses the settings of the promoted release

- **WHEN** a setting of `staging` changes on `main` after the release in `dev`
- **THEN** a promotion does not use it until the context is released in `dev` again, and a context without settings in the promoted commit is refused with that next step
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_promotion_uses_the_settings_of_the_promoted_release`

#### Scenario: A promotion checks the settings and secrets of the promoted code

- **WHEN** the promoted commit requires a key that `staging` does not give
- **THEN** the run names the service, the key, the commit and the release in `dev` that is needed, and writes nothing, and the code of the promoted commit is read, not the one of the checkout
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_promotion_checks_the_settings_and_secrets_of_the_promoted_code`

#### Scenario: A promotion needs the commit in the checkout

- **WHEN** the promoted commit is not in the checkout
- **THEN** the run fails and names the commit
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_promotion_needs_the_commit_in_the_checkout`

#### Scenario: The stores of staging are released from main and alone

- **WHEN** `platform` is released to `staging`
- **THEN** it gets the commit of the checkout, and a call that also names a context is refused
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_the_stores_of_staging_are_released_from_main_and_alone`

#### Scenario: A failed promotion restores the group

- **WHEN** one service of two promoted contexts does not get healthy
- **THEN** one commit restores both contexts in `staging`, the run fails with the reason, and `dev` does not change
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_failed_promotion_restores_the_group`

#### Scenario: A promotion switches staging on

- **WHEN** `staging` is off
- **THEN** the environment is switched on and its stores get healthy before the release is written
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_promotion_switches_staging_on`

#### Scenario: A promoted web app gets the image of its environment

- **WHEN** a web app that runs in `dev` is promoted while the CI has built a newer commit
- **THEN** `staging` gets the image that was built for `staging` from the commit that runs in `dev`
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_promoted_web_app_gets_the_image_of_its_environment`

#### Scenario: A promotion takes no image of a newer build

- **WHEN** a newer build has the same image for `dev` and another one for `staging`, because only an address of `staging` changed
- **THEN** `staging` gets the image of the build that runs in `dev`
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_promotion_takes_no_image_of_a_newer_build`

#### Scenario: A promotion after a rollback finds the newest migrations

- **WHEN** a context was rolled back in `dev` and is promoted
- **THEN** `staging` gets the older service image and the newest migration image, as `dev` runs them
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_promotion_after_a_rollback_finds_the_newest_migrations`

#### Scenario: A release without a kept build is not promoted

- **WHEN** no build holds the image that runs in `dev`
- **THEN** the promotion is refused and names the release in `dev` that is needed first
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_release_from_before_the_builds_is_not_promoted`
