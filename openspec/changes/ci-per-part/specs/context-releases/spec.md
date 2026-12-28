## REMOVED Requirements

### Requirement: Staging is the second environment

**Reason**: `dev` has the limits and time windows of the e2e now, and `staging` is used only for a production deploy.

**Migration**: "Staging is the environment before production".

### Requirement: A merge releases the contexts it changed

**Reason**: `dev` is released by itself now, so its scenario "Nothing is released by itself" is no longer true.

**Migration**: "A merge releases its changed contexts".

## ADDED Requirements

### Requirement: A merge releases its changed contexts

After the CI of a merge, `pipeline.py auto <env>` SHALL release every `auto` context whose code or settings changed after the newest commit that was tried in that environment, one after
another. A context without a green build SHALL be named and left as it is, which is no error of this run, because the CI is red for it. A context that failed SHALL wait for a newer change, and one that was rolled back for a
change that is merged after the rollback. A release that was interrupted SHALL be started again. One context that fails
SHALL NOT keep another from its release, and SHALL make the run fail. `auto` SHALL be allowed for `dev` only; `platform` SHALL stay `manual`. One run SHALL be followed by one e2e of all contexts that it released ("A release to dev is followed by its e2e" of `release-e2e`).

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

#### Scenario: Only dev is released by itself and never its stores

- **WHEN** the `ci.yaml` files of the repository are read
- **THEN** every context is `auto` for `dev` and `manual` for `staging`, and `platform` is `manual` in both
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_only_dev_is_released_by_itself_and_never_its_stores`

#### Scenario: An automatic run has one e2e for what it released

- **WHEN** an automatic run releases several contexts, and in a later one a context fails and the e2e is red
- **THEN** each run has one e2e of the contexts it released, the run fails and names both faults, and the healthy release stays
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_an_automatic_run_has_one_e2e_for_the_contexts_it_released`

### Requirement: Staging is the environment before production

`staging` SHALL run the stores and the services of `dev`, in the namespace `agora-staging`, with `ENV` `staging`, its own hosts under `staging.localtest.me` and its own generated Secrets.
It SHALL have no mock data, except `payment`, which runs with `ENV` `test` and the mock payment provider, because the strict mode refuses it and no real provider exists. Its first state SHALL be off. It SHALL have the gateway limits and the short time windows of the e2e stack on compose, and `dev` SHALL have the same ones, so that e2e can run in both. It SHALL stay off except while a deploy to production is prepared. The stores of every environment SHALL keep their data on claims.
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

#### Scenario: Dev and staging have the limits and windows of the e2e

- **WHEN** the services of `staging` and of `dev` are rendered
- **THEN** in both the rate limits equal those of compose and the windows of identity, listing, order, payment and the search indexer those of `e2e/compose/standing.yaml`
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_dev_and_staging_have_the_limits_and_windows_of_the_e2e`
