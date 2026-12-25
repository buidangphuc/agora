## ADDED Requirements

### Requirement: An environment is a folder

An environment SHALL be the folder `infra/gitops/envs/<env>/` with `stores.yaml`, `state.yaml`, `values.yaml` and one `services/<svc>.yaml` for each service that runs there. The same two
ApplicationSets SHALL serve every folder: the Applications are named `<env>-<service>` and run in the namespace `agora-<env>`. Settings that all environments share SHALL be in `envs/common.yaml`.
No object of an environment SHALL name a namespace or a host of another one.
The shared files of `buyer` and `notification` hold the host `marketplace.localtest.me`, which the previews use; an environment that runs one of them SHALL set its own host. A service with an ingress SHALL be served over https only.

#### Scenario: Every environment folder is complete

- **WHEN** the folders of `infra/gitops/envs` are read
- **THEN** each has the four parts, `running` is true or false, every store is a manifest of `infra/gitops/platform`, and every service has a file in `services/`
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_every_environment_folder_is_complete`

#### Scenario: The template names no environment

- **WHEN** the ApplicationSets, the root Application and the Makefile of the cluster are read
- **THEN** none of them names an environment, and the name and the namespace of every Application come from the folder
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_the_template_names_no_environment`

#### Scenario: No rendered object names another environment

- **WHEN** every service file and every store is rendered for each environment
- **THEN** every object is in `agora-<env>`, no value names the namespace of another environment, and none names the old stack except the shared default host of the buyer app in `buyer` and `notification` while they run in no environment
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_no_rendered_object_names_another_environment`

#### Scenario: Hosts belong to the environment and use https

- **WHEN** the services of an environment are rendered
- **THEN** every public address ends with `<env>.localtest.me`, and every ingress redirects to https
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_public_hosts_belong_to_the_environment_and_use_https`

#### Scenario: An unknown environment gets no secrets

- **WHEN** the secrets script runs without an environment, for the folder of the previews, or for a folder that does not exist
- **THEN** it fails and creates nothing
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_an_unknown_environment_gets_no_secrets`

### Requirement: An environment can be off

`running` in `state.yaml` SHALL say whether an environment has pods. ArgoCD SHALL read it at the head of `ci/gitops`, while chart and settings stay at the commit of the release. With `running: false`
the services SHALL render 0 replicas, no autoscaler and no migration Job, and the stores 0 replicas and no Job. Claims, Services and ConfigMaps SHALL stay.

#### Scenario: The state is read at the head

- **WHEN** the ApplicationSets are read
- **THEN** the state file is read on `main`, its value reaches every Application as the Helm parameter `running`, and no source names `main`
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_the_state_is_read_at_the_head_and_passed_as_a_boolean`

#### Scenario: A service of an environment that is off has no pod

- **WHEN** every service is rendered with `running` false
- **THEN** its Deployment has 0 replicas, with autoscaling too, and no Job or autoscaler is rendered
- **VERIFIED BY**: `infra/gitops/tests/test_chart_render.py` `test_a_service_that_does_not_run_has_no_pod_no_job_and_no_autoscaler`

#### Scenario: Stores of an environment that is off keep their data

- **WHEN** the stores are rendered with `running` false
- **THEN** every Deployment has 0 replicas, no Job is left, and every other object is unchanged
- **VERIFIED BY**: `infra/gitops/tests/test_stores_chart.py` `test_stores_that_do_not_run_keep_everything_but_pods_and_jobs`

#### Scenario: Running stores are the raw manifests

- **WHEN** the stores are rendered with `running` true
- **THEN** the objects equal the raw files, which the previews read directly
- **VERIFIED BY**: `infra/gitops/tests/test_stores_chart.py` `test_running_stores_are_the_raw_manifests`

#### Scenario: An unknown store is refused

- **WHEN** a store without a manifest is listed
- **THEN** rendering fails and names it
- **VERIFIED BY**: `infra/gitops/tests/test_stores_chart.py` `test_an_unknown_store_is_refused`

## MODIFIED Requirements

### Requirement: A context is released through one file per environment

`tools/devenv/deploy.py <env> <context>...` SHALL write
`envs/<env>/releases/<context>.yaml` in `ci/gitops` through the one writer. It SHALL change nothing in the cluster itself except adding missing generated Secrets
of the environment and asking ArgoCD to read Git again or to stop a sync. An unknown environment or context, or a context without settings in the environment, SHALL fail before anything is written. The migration image of a context SHALL be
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

#### Scenario: A missing secret stops the release

- **WHEN** the secrets script fails
- **THEN** nothing is tested, built or written
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_missing_secret_stops_the_release`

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

- **WHEN** the ApplicationSets of the environments are read
- **THEN** they find release files on `main`, and every source of an Application uses the commit named in the release file
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_release_files_are_read_at_the_head_and_settings_at_their_revision`

### Requirement: Dev is an environment of its own

The environment `dev` SHALL run in the namespace `agora-dev` with its own stores and without the services of machine learning. A secret that
a service cannot start without SHALL be generated by `infra/cluster/env-secrets.sh <env>` when the cluster is created and before each release, in the Secrets that the chart and the stores read
(`<service>-env`, `<service>-migrate` and `postgres-passwords`), and SHALL NOT be in Git. An existing Secret SHALL keep its values; only a missing key is added.
`secrets.keys` of the service names the keys, and `secrets.extraKeys` in the settings of an environment adds more. A key that the script cannot generate SHALL stop it, with every such name,
before it creates a key of a service. The Secret of `identity` SHALL hold the seed of a first admin in `dev` only.

#### Scenario: Dev services run the released image inside their own namespace

- **WHEN** each service with settings for `dev` is rendered
- **THEN** its containers and its migration Job run the tags of the release, every object is in `agora-dev`, and no address names another environment
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_dev_services_run_the_released_image_inside_their_own_namespace`

#### Scenario: The stores of dev exist

- **WHEN** the list of stores is read
- **THEN** every entry is a manifest of `infra/gitops/platform`
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_the_stores_of_dev_exist`

#### Scenario: Removing a release file keeps the stores

- **WHEN** the release file of the stores is removed
- **THEN** the ApplicationSet does not delete the stores
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_removing_a_release_file_keeps_the_stores`

#### Scenario: The secrets of dev are named, not committed

- **WHEN** the services of `dev` that own a database are rendered
- **THEN** the pod reads the Secret `<service>-env` of the cluster, the migration Job reads `<service>-migrate`, and no file of `dev` holds a private key or a database address
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_the_secrets_of_dev_are_named_not_committed`

#### Scenario: The secrets of dev are generated once

- **WHEN** the secrets script runs on a cluster without Secrets, and again when they exist
- **THEN** the first run creates exactly `postgres-passwords` and the Secrets that the services of `dev` read: `<service>-env` with exactly the keys that `secrets.keys` and `secrets.extraKeys` name, and `<service>-migrate` with `DATABASE_URL`; the random keys differ from each other, the second run changes none, and no value is printed
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_the_secrets_of_dev_are_generated_once`

#### Scenario: A key that nobody can generate is named

- **WHEN** the settings name two keys that the script cannot generate, and later one of them was added by hand
- **THEN** the script fails and names both without creating a key of a service, and then names only the other one
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_a_key_that_nobody_can_generate_is_named`

#### Scenario: Only dev has a seeded admin

- **WHEN** the settings of all environments are read
- **THEN** only `identity` in `dev` names the keys of the seed
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_only_dev_has_a_seeded_admin`

### Requirement: A release tests and builds only what changed

`deploy.py` SHALL release Go services and web apps, and refuse others. It SHALL compare the code with the commit of the last healthy release of the context in that environment, test the changed services with the gate
(`UNITS=... ci_local.sh go web`, only the jobs that are needed), and build their images from the committed code. A service without a change SHALL keep its image. Documents SHALL NOT count as
a change. Uncommitted changes and a failing test SHALL stop the run before anything is built or written.
A web app SHALL be built with the addresses in `build` of `envs/<env>/services/<app>.yaml`, and built again when that file changed. An address that its Dockerfile takes and that has no value SHALL
stop the run before the tests.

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
- **THEN** the gate runs the job of their kind for exactly these services, and its failure is the failure of the run
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_the_gate_tests_the_named_services`

#### Scenario: After a failed release the same code is tested and built again

- **WHEN** a release failed and is started again without a new commit
- **THEN** the changed service is tested and built again
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_after_a_failed_release_the_same_code_is_tested_and_built_again`

#### Scenario: A web app is built with the addresses of its environment

- **WHEN** a Go service and a web app are built together
- **THEN** the web app uses its own Dockerfile and gets every `NEXT_PUBLIC_*` value from the settings of the environment
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_web_app_is_built_with_the_addresses_of_its_environment`

#### Scenario: A web app without an address is refused

- **WHEN** the Dockerfile takes an address that the settings do not hold
- **THEN** the run names it, and nothing is tested, built or written
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_web_app_without_an_address_is_refused`

#### Scenario: A changed address builds only the web app again

- **WHEN** the settings of a web app and of a Go service change
- **THEN** the web app is built again and the Go service keeps its image
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_changed_address_builds_only_the_web_app_again`

#### Scenario: A Python service is refused

- **WHEN** a release holds a changed Python service
- **THEN** the run fails and names the kind
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_python_service_is_refused`
