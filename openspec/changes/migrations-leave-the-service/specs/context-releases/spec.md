## MODIFIED Requirements

### Requirement: A context is released through one file per environment

`tools/devenv/deploy.py <env> <context>...` SHALL write
`envs/<env>/releases/<context>.yaml` in `ci/gitops` through the one writer. It SHALL change nothing in the cluster itself except asking ArgoCD to read
Git again or to stop a sync. An unknown environment or context, or a context without settings in the environment, SHALL fail before anything is written. The migration image of a context SHALL be
built once per release when a changed service of it has a database. The same code SHALL give a Go service the same image, and the same runner and SQL SHALL give a
context the same migration image, with or without a build cache: an image SHALL hold no time and no provenance record, so that a release with only new SQL restarts no pod
and a release without new SQL can be rolled back. A release SHALL count as healthy only when the Application runs its migration image too.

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

#### Scenario: New SQL releases a new migration image
- **WHEN** only a migration of `promotion` changes
- **THEN** `promotion` gets a new migration image and keeps its service image, `referral` keeps both, and the image is built once
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_an_sql_change_releases_a_new_migration_image`

#### Scenario: The same code gives the same image
- **WHEN** a Go service is built again and only SQL, or nothing, has changed, or a migration image is built again from the same runner and SQL
- **THEN** the image has the same tag as before
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_the_same_code_gives_the_same_image`

#### Scenario: A release waits for its migration image
- **WHEN** only the migration image changes and the old Application is still Synced and Healthy
- **THEN** the release is not marked `healthy` until the Application names the new migration image
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_release_waits_for_its_migration_image`

### Requirement: Dev is an environment of its own

The environment `dev` SHALL run in the namespace `agora-dev` with its own stores and without the services of machine learning. A secret that
a service cannot start without SHALL be generated when the cluster is created, in the Secrets that the chart and the stores read
(`<service>-env`, `<service>-migrate` and `postgres-passwords`), and SHALL NOT be in Git. An existing Secret SHALL keep its values; only a missing key is added.

#### Scenario: Dev services run the released image inside their own namespace

- **WHEN** each service with settings for `dev` is rendered
- **THEN** its containers and its migration Job run the tags of the release, every object is in `agora-dev`, and no address names another environment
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
- **THEN** the pod reads the Secret `<service>-env` of the cluster, the migration Job reads `<service>-migrate`, and no file of `dev` holds a private key or a database address
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_the_secrets_of_dev_are_named_not_committed`

#### Scenario: The secrets of dev are generated once

- **WHEN** the secrets script runs on a cluster without Secrets, and again when they exist
- **THEN** the first run creates exactly `postgres-passwords` and the Secrets that the services of `dev` read: `<service>-env` with exactly the keys that `secrets.keys` of the service names, and `<service>-migrate` with `DATABASE_URL`; the random keys differ from each other, the second run changes none, and no value is printed
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_the_secrets_of_dev_are_generated_once`

### Requirement: A context can be rolled back

`deploy.py <env> <context>... --rollback` SHALL write the healthy release before the current one, with its images and settings, without a test or a build, and
SHALL keep the newest migration image. It SHALL change nothing when a context has no such release, or when only the SQL
differs from the release before the current one, because a rollback does not undo SQL. Releases from before the release file was removed SHALL NOT count.

#### Scenario: A rollback keeps the newest migrations

- **WHEN** a context is rolled back
- **THEN** it runs the images of the earlier release, its migration image stays the newest, and nothing is tested or built
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_rollback_keeps_the_newest_migrations`

#### Scenario: A rollback without an earlier release changes nothing

- **WHEN** the context had only one release
- **THEN** the command fails, names the context, and nothing is committed
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_rollback_without_an_earlier_release_changes_nothing`

#### Scenario: A removed release file starts the history again

- **WHEN** the release file of a context was removed and the context was released again
- **THEN** a rollback finds no earlier release and fails
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_removed_release_file_starts_the_history_again`

#### Scenario: A rollback does not undo SQL

- **WHEN** the healthy release before the current one differs only in its migration image
- **THEN** the command fails, says that only the SQL differs, and nothing is committed
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_rollback_past_new_sql_is_refused`

#### Scenario: A rollback after a restore goes to the release before it

- **WHEN** a failed release was replaced by the last healthy one and the context is rolled back
- **THEN** it runs the images of the release before the restored one, and its migration image stays the newest
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_rollback_after_a_restore_goes_to_the_release_before_it`
