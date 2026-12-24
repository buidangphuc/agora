# context-releases Specification

## Purpose
How a bounded context is released to an environment through GitOps: its release file, the pinned settings, the environment `dev`,
and when a release counts as done.

## Requirements

### Requirement: A context is released through one file per environment

`tools/devenv/deploy.py <env> <context>...` SHALL write
`envs/<env>/releases/<context>.yaml` in `ci/gitops` through the one writer. It SHALL change nothing in the cluster itself except asking ArgoCD to read
Git again or to stop a sync. An unknown environment or context, or a context without settings in the environment, SHALL fail before anything is written.

#### Scenario: A release names the services and the settings of one context

- **WHEN** a context is released
- **THEN** its release file names the context, the commit of the code, each of its services with the tag of its image and of its migration image, and the commit of the settings, and no other release file is written
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_release_names_the_services_and_the_settings_of_one_context`

#### Scenario: Contexts released together are one commit

- **WHEN** the stores and two contexts are released in one call
- **THEN** one commit holds the three release files, and a second one marks them `healthy`
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_contexts_released_together_are_one_commit`

#### Scenario: An unknown target changes nothing

- **WHEN** the environment or a context is unknown, or the context has no settings in the environment
- **THEN** the call fails, names the target, and nothing is committed
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_an_unknown_target_changes_nothing`

### Requirement: Settings are pinned by the release

A release file SHALL name the last commit of `ci/gitops` that changed the chart or the settings, and ArgoCD SHALL read both at that commit. A
change that is only published SHALL NOT change a running service.

#### Scenario: Changed settings reach only the context that is released

- **WHEN** settings change, `infra/gitops` is published, and one context is released
- **THEN** publishing changes no release file, and only the release file of that context names the new settings
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_changed_settings_reach_only_the_context_that_is_released`

#### Scenario: A release file does not count as a setting

- **WHEN** a second context is released without a change of the settings
- **THEN** it names the same commit of the settings as the first one
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_release_file_does_not_count_as_a_setting`

#### Scenario: Release files are read at the head and settings at their revision

- **WHEN** the ApplicationSets of `dev` are read
- **THEN** they find release files on `main`, and every source of an Application uses the commit named in the release file
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_release_files_are_read_at_the_head_and_settings_at_their_revision`

### Requirement: Dev is an environment of its own

The environment `dev` SHALL run in the namespace `agora-dev` with its own stores, without Vault and without the services of machine learning. A secret that
a service cannot start without SHALL be generated when the cluster is created, and SHALL NOT be in Git.

#### Scenario: Dev services run the released image inside their own namespace

- **WHEN** each service with settings for `dev` is rendered
- **THEN** its containers and its migration Job run the tags of the release, every object is in `agora-dev`, no address names another environment, and it needs no Vault
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_dev_services_run_the_released_image_inside_their_own_namespace`

#### Scenario: The stores of dev exist

- **WHEN** the list of stores is read
- **THEN** every entry is a manifest of `infra/gitops/platform`
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_the_stores_of_dev_exist`

#### Scenario: Removing a release file keeps the stores

- **WHEN** the release file of the stores is removed
- **THEN** the ApplicationSet does not delete the stores
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_removing_a_release_file_keeps_the_stores`

#### Scenario: The secrets of dev are named, not committed

- **WHEN** the services of `dev` that own a database are rendered
- **THEN** the pod and the migration Job read a Secret of the cluster, and no file of `dev` holds a private key or a database address
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_the_secrets_of_dev_are_named_not_committed`

### Requirement: A release is done when the released version runs

The command SHALL wait until every service of the release is synced with the settings and the image of the release and is Healthy. It SHALL fail
otherwise, and SHALL NOT leave a sync behind that blocks the next release.

#### Scenario: Healthy alone is not enough

- **WHEN** an Application is Healthy but has older settings, another image, a failed sync of this release, or is not synced
- **THEN** the release counts as not done, with the reason
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_healthy_alone_is_not_enough`

#### Scenario: A sync of an older release is stopped

- **WHEN** ArgoCD still works on an older release of the service
- **THEN** that sync is stopped, so the new release can start
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_sync_of_an_older_release_is_stopped`

#### Scenario: A running sync of this release is left alone

- **WHEN** ArgoCD works on the release that was just written
- **THEN** its sync is not stopped
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_running_sync_of_this_release_is_left_alone`

#### Scenario: A release that does not get healthy is stopped and is an error

- **WHEN** a service is not Healthy in time
- **THEN** the call fails, names the service and the reason, and stops the running sync
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_release_that_does_not_get_healthy_is_stopped_and_is_an_error`

### Requirement: A release tests and builds only what changed

`deploy.py` SHALL compare the code with the commit of the last healthy release of the context in that environment, test the changed services with the gate
(`UNITS=... ci_local.sh go`), and build their images from the committed code. A service without a change SHALL keep its image. Documents SHALL NOT count as
a change. Uncommitted changes and a failing test SHALL stop the run before anything is built or written.

#### Scenario: Only changed services are tested and built

- **WHEN** one of two services of a context changed, the other got a new README, and another context changed too
- **THEN** only the changed service is tested and built, and the other keeps its image
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_only_changed_services_are_tested_and_built`

#### Scenario: Uncommitted code is refused

- **WHEN** the checkout has uncommitted changes
- **THEN** the run fails and nothing is built
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_uncommitted_code_is_refused`

#### Scenario: A failing test stops the release

- **WHEN** a test of a changed service fails
- **THEN** nothing is built and no release file is written
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_failing_test_stops_the_release`

#### Scenario: The gate tests the named services

- **WHEN** services are tested
- **THEN** the gate runs its `go` job for exactly these services, and its failure is the failure of the run
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_the_gate_tests_the_named_services`

#### Scenario: After a failed release the same code is tested and built again

- **WHEN** a release failed and is started again without a new commit
- **THEN** the changed service is tested and built again
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_after_a_failed_release_the_same_code_is_tested_and_built_again`

### Requirement: A failed release returns to the last healthy one

A release file SHALL carry the status `pending` until every service runs the released version, and `healthy` after that. When a service does not get healthy, the
command SHALL write the last healthy release of every context of the call back as one commit, wait for it, and fail. The image that runs the migrations SHALL
stay the newest one whose migration ran, because an older one does not know the version of the database.

#### Scenario: A failed release returns to the last healthy one

- **WHEN** one service of two contexts that are released together does not get healthy
- **THEN** one commit restores both contexts, and the run fails with the reason
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_failed_release_returns_to_the_last_healthy_one`

#### Scenario: A first release that fails has nothing to restore

- **WHEN** the first release of a context fails
- **THEN** the run says so, and the release stays `pending`
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_first_release_that_fails_has_nothing_to_restore`

#### Scenario: A restore keeps new migrations only when they ran

- **WHEN** a release fails after its migration ran, or because its migration failed
- **THEN** the restored release runs the new migration image in the first case and the old one in the second
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_restore_keeps_new_migrations_only_when_they_ran`

### Requirement: A context can be rolled back

`deploy.py <env> <context>... --rollback` SHALL write the healthy release before the current one, with its images and settings, without a test or a build, and
SHALL keep the newest migration image. It SHALL change nothing when a context has no such release.

#### Scenario: A rollback keeps the newest migrations

- **WHEN** a context is rolled back
- **THEN** it runs the images of the earlier release, its migration image stays the newest, and nothing is tested or built
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_rollback_keeps_the_newest_migrations`

#### Scenario: A rollback without an earlier release changes nothing

- **WHEN** the context had only one release
- **THEN** the command fails, names the context, and nothing is committed
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_rollback_without_an_earlier_release_changes_nothing`
