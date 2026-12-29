## REMOVED Requirements

### Requirement: A merge releases its changed contexts

**Reason**: a scenario of it is gone with this change; the rest stays under a new name.

**Migration**: "A merge releases the stores and contexts that it changed".

### Requirement: An environment runs every service of the shop

**Reason**: a scenario of it is gone with this change; the rest stays under a new name.

**Migration**: "Each environment runs every service of the shop".

## MODIFIED Requirements

### Requirement: Each context says how it is released

A context with settings in an environment SHALL have a `ci.yaml` beside its code with `auto` or `manual` for that environment. `staging` SHALL accept only `manual`. `platform` has no such file and SHALL be `auto` for `dev`. The CI SHALL refuse a missing
file, an unknown key, environment or value, and code of a context that uses a path of another context. Files that already do so are listed, and the list SHALL
only shrink.

#### Scenario: A wrong ci file is refused

- **WHEN** the `ci.yaml` of a context is missing, or has an unknown key, environment or value
- **THEN** the check fails and names the file and the entry
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_wrong_ci_file_is_refused`

#### Scenario: A context that uses another context is refused

- **WHEN** code of a context, or its inputs in `units.yaml`, name a path of another context
- **THEN** the check fails and names the file, and it also fails when a listed exception is no longer needed
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_context_that_uses_another_context_is_refused`

#### Scenario: The repository passes its own check

- **WHEN** the CI runs its job `repo`
- **THEN** the check runs on the `ci.yaml` files of the repository and finds nothing
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_the_repository_passes_its_own_check`

## ADDED Requirements

### Requirement: A merge releases the stores and contexts that it changed

After the CI of a merge, `pipeline.py auto <env>` SHALL release every `auto` context whose code or settings changed after the newest commit that was tried in that environment, one after
another. A context without a green build SHALL be named and left as it is, which is no error of this run, because the CI is red for it. A context that failed SHALL wait for a newer change, and one that was rolled back for a
change that is merged after the rollback. A release that was interrupted SHALL be started again. One context that fails
SHALL NOT keep another from its release, and SHALL make the run fail. `auto` SHALL be allowed for `dev` only. `platform` SHALL be released first when its stores changed, and nothing after it when it fails. One run SHALL be followed by one e2e of all contexts that it released ("A release to dev is followed by its e2e" of `release-e2e`).

#### Scenario: Only changed contexts are released

- **WHEN** a merge changes one context, the settings of a second one, and only `ci.yaml` or documents of a third one
- **THEN** the first two are released and the third one is not
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_only_changed_contexts_are_released`

#### Scenario: A manual context waits for the form

- **WHEN** a merge changes a context that is `manual`
- **THEN** the run names it and does not release it
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_manual_context_waits_for_the_form`

#### Scenario: A rolled back context waits for a newer change

- **WHEN** a context was rolled back, or its release failed, and an automatic run starts
- **THEN** it is not released until a newer commit changes it
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_rolled_back_or_failed_context_waits_for_a_newer_change`

#### Scenario: A rollback also holds a change that was not released yet

- **WHEN** a context is rolled back while a merged change of it waits for its release
- **THEN** automatic runs leave the context as it is until another commit changes it
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_rollback_also_holds_a_change_that_was_not_released_yet`

#### Scenario: An interrupted release is started again

- **WHEN** a run was stopped while a release was `pending`
- **THEN** the next automatic run releases it, but an interrupted rollback is not undone
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_an_interrupted_release_is_started_again`

#### Scenario: A version that is not from main is replaced

- **WHEN** the environment runs a version of a commit that is not on `main`, and an automatic run starts
- **THEN** the context is released from `main`
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_version_that_is_not_from_main_is_replaced`

#### Scenario: One failing context does not stop the others

- **WHEN** one of two changed contexts does not get healthy
- **THEN** the other one is released, and the run fails and names the first one
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_one_failing_context_does_not_stop_the_others`

#### Scenario: Without the environment nothing is released

- **WHEN** the cluster is off or does not run the environment
- **THEN** an automatic run says so and ends without an error, a deploy or rollback fails, and nothing is written
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_without_the_environment_nothing_is_released`

#### Scenario: Only dev is released by itself

- **WHEN** the `ci.yaml` files of the repository are read
- **THEN** every context is `auto` for `dev` and `manual` for `staging`
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_only_dev_is_released_by_itself`

#### Scenario: An automatic run has one e2e for what it released

- **WHEN** an automatic run releases several contexts, and in a later one a context fails and the e2e is red
- **THEN** each run has one e2e of the contexts it released, the run fails and names both faults, and the healthy release stays
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_an_automatic_run_has_one_e2e_for_the_contexts_it_released`

### Requirement: Each environment runs every service of the shop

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
