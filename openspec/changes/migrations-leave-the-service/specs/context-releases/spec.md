## MODIFIED Requirements

### Requirement: A context is released through one file per environment

`tools/devenv/deploy.py <env> <context>...` SHALL write
`envs/<env>/releases/<context>.yaml` in `ci/gitops` through the one writer. It SHALL change nothing in the cluster itself except asking ArgoCD to read
Git again or to stop a sync. An unknown environment or context, or a context without settings in the environment, SHALL fail before anything is written. The migration image of a context SHALL be
built once per release when a changed service of it has a database. A release SHALL count as healthy only when the Application runs its migration image too.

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

#### Scenario: A release waits for its migration image
- **WHEN** only the migration image changes and the old Application is still Synced and Healthy
- **THEN** the release is not marked `healthy` until the Application names the new migration image
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_release_waits_for_its_migration_image`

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
- **THEN** the pod and the migration Job each read their own Secret of the cluster, and no file of `dev` holds a private key or a database address
- **VERIFIED BY**: `infra/gitops/tests/test_dev_environment.py` `test_the_secrets_of_dev_are_named_not_committed`
