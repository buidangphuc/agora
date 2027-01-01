# context-releases Specification

## Purpose
How a bounded context is released to an environment through GitOps: its release file, the pinned settings, the environment `dev`,
and when a release counts as done.

## Requirements

### Requirement: A context is released through one file per environment

`tools/devenv/deploy.py <env> <context>...` SHALL write
`envs/<env>/releases/<context>.yaml` in `ci/gitops` through the one writer. It SHALL change nothing in the cluster itself except adding missing generated Secrets
of the environment and asking ArgoCD to read Git again or to stop a sync. An unknown environment or context, or a context without settings in the environment, SHALL fail before anything is written. The CI SHALL build the migration image of a context
once per run when a changed service of it has a database. The same code SHALL give a Go service the same image, and the same runner and SQL SHALL give a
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
- **WHEN** only a migration of `promotion` changes, and the CI and a release run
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
- **THEN** nothing is written
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_missing_secret_stops_the_release`

### Requirement: Settings are pinned by the release

A release file SHALL name the last commit of `ci/gitops` that changed the chart or the settings, and ArgoCD SHALL read both at that commit. A
change that is only published SHALL NOT change a running service. In an environment that receives promotions, the release of a context SHALL name the
commit of the settings that the promoted release names, also when a newer one exists.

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

### Requirement: A failed release returns to the last healthy one

A release file SHALL carry the status `pending` until every service runs the released version, and `healthy` after that. When a service does not get healthy, the
command SHALL write the last healthy release of every context of the call back as one commit, wait for it, and fail. A context of that call that was never
healthy in the environment SHALL lose its release file in the same commit, and the message SHALL name it. When no context of the call has a healthy release, or `platform` has none, nothing SHALL be restored or removed. The image that runs the migrations SHALL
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

#### Scenario: A failed group removes a context that was never healthy

- **WHEN** a context with a healthy release and one without are released together, and a service does not get healthy
- **THEN** one commit restores the first and removes the release file of the second, the message names both, and the second can be released again
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_failed_group_removes_a_context_that_was_never_healthy`

#### Scenario: Stores that were never healthy are not removed

- **WHEN** the first release of the stores fails in a call with a context that has a healthy release
- **THEN** nothing is restored or removed, and the run says that the stores have no healthy release
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_stores_that_were_never_healthy_are_not_removed`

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

### Requirement: An environment is a folder

An environment SHALL be the folder `infra/gitops/envs/<env>/` with `stores.yaml`, `state.yaml`, `values.yaml` and one `services/<svc>.yaml` for each service that runs there. The same two
ApplicationSets SHALL serve every folder: the Applications are named `<env>-<service>` and run in the namespace `agora-<env>`. Settings that all environments share SHALL be in `envs/common.yaml`.
No object of an environment SHALL name a namespace or a host of another one.
The shared files of `buyer` and `notification` hold the host `marketplace.localtest.me`; an environment that runs one of them SHALL set its own host. A service with an ingress SHALL be served over https only.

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

- **WHEN** the secrets script runs without an environment, or for a folder that does not exist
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
- **THEN** the objects equal the raw files
- **VERIFIED BY**: `infra/gitops/tests/test_stores_chart.py` `test_running_stores_are_the_raw_manifests`

#### Scenario: An unknown store is refused

- **WHEN** a store without a manifest is listed
- **THEN** rendering fails and names it
- **VERIFIED BY**: `infra/gitops/tests/test_stores_chart.py` `test_an_unknown_store_is_refused`

### Requirement: Contracts are compared before a context moves alone

`tools/devenv/compat.py` SHALL compare, for contexts that move to given commits, each direct call between a moved context and a context that runs in the
environment. The calls and services of a context SHALL be those of `units.yaml` at the commit of that context, not of the checkout. It SHALL refuse the pair when a `.proto` file of a package that the provider serves, or of `platform/common`, differs between the two commits, and SHALL name the context to add.
It SHALL NOT add a context by itself. Comments, spaces and line breaks SHALL NOT count as a difference.

#### Scenario: A caller before its provider is refused

- **WHEN** a context moves to a commit with other contracts of a unit it calls, and the context of that unit stays
- **THEN** the pair is refused, and the message names caller, provider, package, both commits and the context to add
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_a_caller_before_its_provider_is_refused_and_the_provider_is_named`

#### Scenario: A provider before its caller is refused

- **WHEN** a context moves to a commit with other contracts of its own, and its callers stay
- **THEN** each calling context is named, and the gateway counts as a caller
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_a_provider_before_its_caller_is_refused_and_the_caller_is_named`

#### Scenario: Equal contracts pass

- **WHEN** only code or tests differ between the two commits
- **THEN** nothing is refused
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_equal_contracts_are_accepted`

#### Scenario: A change that the moved context does not use passes

- **WHEN** the contracts of a unit differ that the moved context neither is nor calls
- **THEN** nothing is refused
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_a_change_that_no_moved_context_uses_passes`

#### Scenario: A changed comment is no difference

- **WHEN** two commits differ in the comments, spaces or line breaks of a `.proto` file, and then in a number or a text value of it
- **THEN** the first pair passes and the second is refused
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_a_changed_comment_is_no_other_contract`

#### Scenario: A group passes at one commit only

- **WHEN** a caller and its provider move together
- **THEN** they pass at the same commit, and with different contracts at two commits the message asks for one commit
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_contexts_that_move_together_pass_at_one_commit_only`

#### Scenario: What does not run is no partner

- **WHEN** a called context, or one service of it, does not run in the environment
- **THEN** it is not compared
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_what_does_not_run_in_the_environment_is_no_partner`

#### Scenario: A change of the common messages counts for every provider

- **WHEN** `platform/common` differs between the two commits
- **THEN** each pair with a provider of a contract package is refused
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_a_change_of_the_common_messages_counts_for_every_provider`

#### Scenario: Every package of a provider counts

- **WHEN** a unit serves two packages and only the second one differs
- **THEN** the pair is refused and the package is named
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_every_package_of_a_provider_counts`

#### Scenario: A missing commit is an error

- **WHEN** a commit of a moved or a running context is not in the checkout
- **THEN** the check fails and names the commit and the context
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_a_missing_commit_is_an_error`

#### Scenario: An unknown context is an error

- **WHEN** a name is no context of `units.yaml` at its commit
- **THEN** the check fails and names it
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_an_unknown_context_is_an_error`

#### Scenario: The calls of the moved versions count

- **WHEN** the checkout no longer has a call, or the contracts of its provider, but the version of the caller still makes it
- **THEN** the pair is refused, and a caller at a commit without the call is not compared
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_the_calls_of_the_moved_versions_count`

#### Scenario: Contexts have the names of the release files

- **WHEN** the names of the check are compared with the releases of `deploy.py`
- **THEN** they are equal
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_contexts_have_the_names_of_the_release_files`

#### Scenario: Every package has a known provider

- **WHEN** the packages of the contracts are compared with the services that the code registers
- **THEN** each package except `common` and `events` has exactly the providers that serve it, and a new package without one fails the test
- **VERIFIED BY**: `tools/asdlc/tests/test_compat.py` `test_every_package_has_the_providers_that_serve_it`

### Requirement: One file in Git switches an environment on and off

`envs/<env>/state.yaml` in `ci/gitops` SHALL be the only switch of an environment. The repository holds only its first value: publishing SHALL keep the value in Gitea, and the file SHALL NOT count as a setting.
`deploy.py <env> --running on|off` SHALL commit the value and wait: for `on` until every released store and service is Healthy, for `off` until no pod runs. It SHALL NOT scale anything itself.
`off` SHALL be refused, in the same write, while a release of the environment is `pending`. A release that is written back after a failure SHALL be `pending` until it runs.
A deploy or a rollback to an environment that is off SHALL switch it on and wait for its stores before it writes the release, unless it releases the stores themselves; the environment stays on after that. It SHALL wait for the stores in the same way when somebody else switched the environment on while it prepared the release.
A release SHALL NOT be written as `pending`, and SHALL NOT count as healthy, while the environment is off. An automatic run SHALL release nothing to an environment that is off, and
SHALL never switch one on, also when somebody switched it off during the run.

#### Scenario: Publishing keeps the state of an environment

- **WHEN** the state in Gitea differs from the one of the repository, and the repository is published
- **THEN** the state in Gitea stays, a new environment gets the value of the repository, and the state of a folder that the repository no longer has is removed
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_publishing_keeps_the_state_of_an_environment`

#### Scenario: A switch does not count as a setting

- **WHEN** an environment is switched between two releases without a change of the settings
- **THEN** both releases name the same commit of the settings
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_switch_does_not_count_as_a_setting`

#### Scenario: Switching on waits until everything is healthy

- **WHEN** an environment is switched on
- **THEN** one commit changes the state, the command waits for the stores and every released service, and it fails with the name of one that does not get healthy
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_switching_on_waits_until_everything_is_healthy`

#### Scenario: Switching off waits until no pod runs

- **WHEN** an environment is switched off
- **THEN** the command waits until every Application is synced as off and no pod runs, pods of finished Jobs do not count, and it fails with the name of a pod that does not stop
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_switching_off_waits_until_no_pod_runs`

#### Scenario: Switching off is refused while a release is pending

- **WHEN** one release of the environment is `pending`
- **THEN** switching off fails, names the context, and nothing is committed
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_switching_off_is_refused_while_a_release_is_pending`

#### Scenario: Switching off is refused until a restore is done

- **WHEN** a release failed and the last healthy one is written back
- **THEN** the restored release is `pending` and switching off is refused until it runs, and it stays `pending` when it does not get healthy
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_switching_off_is_refused_until_a_restore_is_done`

#### Scenario: A wrong switch changes nothing

- **WHEN** the environment is unknown, or the switch is combined with a context or a rollback
- **THEN** the command fails and nothing is committed
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_wrong_switch_changes_nothing`

#### Scenario: A release switches its environment on first

- **WHEN** a context is deployed or rolled back in an environment that is off
- **THEN** the state is committed, then the stores get healthy, and only then the release is written
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_release_switches_its_environment_on_and_waits_for_the_stores`

#### Scenario: A release waits for stores that somebody else switched on

- **WHEN** the environment was off when a deploy started, and somebody switched it on before the release was written
- **THEN** the deploy waits for the stores before it writes the release, and writes none when they do not get healthy
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_release_waits_for_stores_that_somebody_else_switched_on`

#### Scenario: Stores that do not start stop the release

- **WHEN** the environment was off and its stores do not get healthy
- **THEN** the run fails with the reason, and no release is written
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_stores_that_do_not_start_stop_the_release`

#### Scenario: A release is not healthy while its environment is off

- **WHEN** the Application of a release is Synced and Healthy with `running` false
- **THEN** the release does not count as done
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_release_is_not_healthy_while_its_environment_is_off`

#### Scenario: A release into an environment that was switched off is not written

- **WHEN** somebody switches the environment off after the run looked at it
- **THEN** the write of the release fails, and nothing is committed
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_release_is_not_written_into_an_environment_that_is_off`

#### Scenario: An automatic run leaves an environment that is off alone

- **WHEN** a merge changed a context and the environment is off
- **THEN** the automatic run says so, ends without an error and releases nothing, and the first run after the switch releases the change
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_an_automatic_run_leaves_an_environment_that_is_off_alone`

#### Scenario: An automatic run does not switch an environment on again

- **WHEN** somebody switches the environment off while an automatic run prepares a release
- **THEN** the environment stays off, neither this context nor a later one is released, and the run ends without an error
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_an_automatic_run_does_not_switch_an_environment_on_again`

### Requirement: The settings that a version requires are checked first

For every environment and every Go service in it, each key that the code requires there SHALL be a plain setting with a value or be named in `secrets.keys` or `secrets.extraKeys`. The keys that only the strict mode
requires SHALL count when `ENV` is strict. The repository suite SHALL check all environments, and `deploy.py` SHALL check the services of the call before it creates a Secret; both SHALL name
the service and the key. No settings file SHALL hold a value of a secret key.

#### Scenario: Every environment has the settings its services require

- **WHEN** the code of every Go service of every environment is compared with its settings
- **THEN** no key is missing, and the settings that the check reads are those that the chart renders
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_every_environment_has_the_settings_its_services_require`

#### Scenario: A missing setting is named

- **WHEN** the gateway of `staging` reads no Secret, or an address that `identity` requires is removed or empty
- **THEN** the check names exactly that key
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_a_missing_setting_is_named`

#### Scenario: A key of the strict mode counts only in a strict environment

- **WHEN** the gateway has no `LOG_KEY_FP_SECRET`
- **THEN** it is missing in `staging` and not in `dev`, which has a local default
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_a_key_of_the_strict_mode_counts_only_in_a_strict_environment`

#### Scenario: No settings file holds a value of a secret key

- **WHEN** every settings file of services and environments is read
- **THEN** none sets a secret key, or a key that `secrets.keys` or `secrets.extraKeys` names
- **VERIFIED BY**: `infra/gitops/tests/test_config_agreement.py` `test_no_settings_file_holds_a_value_of_a_secret_key`

#### Scenario: A missing setting stops the release

- **WHEN** a context is released and one of its services misses a key
- **THEN** the run names the service and the key, and no Secret or commit is made
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_missing_setting_stops_the_release`

### Requirement: A context needs the stores of its environment

`deploy.py` SHALL refuse to release or roll back a context while the release `platform` of the environment is missing or its stores are not Healthy. In an environment that is on, the live Application decides:
a `pending` release, which a cancelled run can leave behind, SHALL be waited for and accepted when it is Healthy. In an environment that is off, the release file decides. The message SHALL name the
reason and the command that releases the stores. A call that releases `platform` too SHALL be accepted, except in an environment that receives promotions.

#### Scenario: A context is refused while the stores are not healthy

- **WHEN** the stores were never released, they are not Healthy, or their `pending` release does not get healthy
- **THEN** a deploy and a rollback of a context fail with the reason, and nothing is written
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_context_is_refused_while_the_stores_are_not_healthy`

#### Scenario: A pending release of the stores counts when they are healthy

- **WHEN** a cancelled run left the release `platform` as `pending`, and its stores are Healthy or get so in time
- **THEN** a rollback of a context is done
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_pending_release_of_the_stores_counts_when_they_are_healthy`

### Requirement: Contracts fit before a promotion or a rollback

Before a promotion, and before a rollback in an environment that receives promotions, `deploy.py` SHALL compare the contracts of the contexts of the call with those of the other releases of the environment. It SHALL
refuse the call before anything is written, with all refusals in one message and the call that names the missing contexts too. It SHALL also refuse the call while the release of a context that is not named is `pending` there, so that a group
that was cut off is finished or restored as a group. It SHALL NOT add a context by itself. Contexts of one call SHALL be written
as one commit. `dev` SHALL NOT be compared, because an automatic run releases its contexts one after another.

#### Scenario: A promotion of a caller before its provider is refused

- **WHEN** `edge` is promoted after the contracts of two units it calls changed
- **THEN** one message names both providers and the call with their contexts, nothing is written, and that call is one commit
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_promotion_of_a_caller_before_its_provider_is_refused`

#### Scenario: Contexts that run in dev with other contracts need one commit

- **WHEN** two contexts are promoted together, and their releases in `dev` have different contracts
- **THEN** the call is refused and asks to release them in `dev` in one call first
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_contexts_that_run_in_dev_with_other_contracts_need_one_commit`

#### Scenario: A rollback names the contexts that must go back too

- **WHEN** a context of `staging` is rolled back past a change of the contracts
- **THEN** the rollback is refused and names the contexts, together they go back as one commit, and `dev` does not change
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_rollback_names_the_contexts_that_must_go_back_too`

#### Scenario: A group that was cut off stays together

- **WHEN** a promotion of two contexts was cut off, and then only one of them, or a third one, is promoted or rolled back
- **THEN** the call is refused with the call that names the pending contexts too, and that call finishes the group or restores all of it
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_group_that_was_cut_off_stays_together`

#### Scenario: Dev is not compared

- **WHEN** a context is released to `dev` after the contracts of a unit it calls changed
- **THEN** the contracts are not compared
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_dev_is_not_compared`

### Requirement: A failed migration is left to the owner

When a service of a release does not get healthy, `deploy.py` SHALL read version and dirty mark of its database before it writes the last healthy release back, and SHALL name a dirty database with its version, say that nothing repairs it
and name the runbook. Before a release, a promotion or a rollback, in every environment, a dirty database of a service of the call SHALL stop the run with the same message, before anything is written; in an environment that was off, as soon
as its stores run. An answer that cannot be read SHALL NOT count as clean. `deploy.py` SHALL only read, and SHALL print neither SQL nor a credential nor the answer of Postgres. It SHALL NOT stop a migration Job that runs within its own time limit.
A Job whose log says that the database was already dirty SHALL NOT count as running, because it is a repeated try that was refused. A log that cannot be read SHALL count as running.

#### Scenario: A failed migration names its database and version

- **WHEN** a release or a promotion fails and the database is dirty
- **THEN** the message names database and version and the runbook, also when the restore fails, the state is read before the restore, and the restored release keeps the old migration image
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_failed_migration_names_its_database_and_version`

#### Scenario: A first release with a failed migration names it too

- **WHEN** the first release of a context fails in its migration
- **THEN** the message names database and version beside the missing earlier release
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_first_release_with_a_failed_migration_names_it_too`

#### Scenario: An unknown database after a failed release is named

- **WHEN** a release fails and Postgres gives no answer
- **THEN** the message says that the version of the database is not known, and does not call it dirty
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_an_unknown_database_after_a_failed_release_is_named`

#### Scenario: A dirty database stops a release before its tests

- **WHEN** one database of the call is dirty, still in a migration, or gives no answer
- **THEN** a release, a promotion and a rollback stop with that reason, and nothing is written
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_dirty_database_stops_a_release_before_its_tests`

#### Scenario: A dirty database of an environment that was off stops the release

- **WHEN** the environment is off, the database is dirty, and a release, a promotion or a rollback is started
- **THEN** the environment is switched on, the state is read, and nothing is released
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_dirty_database_of_an_environment_that_was_off_stops_the_release`

#### Scenario: The first release of the stores has no known database

- **WHEN** the stores are released in the same call for the first time
- **THEN** the missing answer does not stop the call
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_the_first_release_of_the_stores_has_no_known_database`

#### Scenario: The state of a migration is only read

- **WHEN** the state is asked
- **THEN** one `SELECT` runs in the Postgres pod of the environment, and an error or an odd answer is not known
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_the_state_of_a_migration_is_only_read`

#### Scenario: A running migration is not cut off

- **WHEN** the waiting time of `deploy.py` ends while a migration Job still runs
- **THEN** it waits longer, up to the time limit of the Job, and stops the sync only after that
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_running_migration_is_not_cut_off`

#### Scenario: A migration that is refused again does not run

- **WHEN** the waiting time of `deploy.py` ends while a migration Job is active, and its log says that the database is already dirty
- **THEN** the Job does not count as running and is not waited for; an active Job whose log is empty or holds anything else still counts
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_migration_that_is_refused_again_does_not_run`

#### Scenario: A migration may run as long as its Job

- **WHEN** the limit of `deploy.py` is compared with the one of the chart
- **THEN** it is not shorter
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_migration_may_run_as_long_as_its_job`

### Requirement: Switching an environment names a dirty database

`deploy.py <env> --running off` SHALL stay possible while a database of a released service is dirty, because the owner must be able to free the memory. Before it commits the switch it SHALL print a warning with each dirty database, its
version and the runbook, and with each database whose version cannot be read.
`deploy.py <env> --running on` SHALL read the databases of the released services as soon as Postgres answers. When one is dirty, the command SHALL fail without waiting for the rest of its time, and SHALL name the database, the version, the
services that do not come back and the runbook. It SHALL NOT stop the start of the other services. A migration that still runs SHALL be waited for and SHALL NOT be called dirty, also when it ends between the look at the database and the look at its Job. When a service is not healthy at the end of the time, the command SHALL look at its database again and SHALL
name it when it is dirty or cannot be read. The state SHALL be read by the function that checks
the databases before a release.

#### Scenario: Switching off warns about a dirty database

- **WHEN** an environment is switched off while one database is dirty and another gives no answer
- **THEN** the warning names the dirty one with version and runbook and the other one as not known, and the environment is switched off; an environment that is already off is not asked
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_switching_off_warns_about_a_dirty_database`

#### Scenario: Switching off without a dirty database warns about nothing

- **WHEN** an environment is switched off and all its databases are clean
- **THEN** no warning is printed
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_switching_off_without_a_dirty_database_warns_about_nothing`

#### Scenario: Switching on names a dirty database

- **WHEN** an environment is switched on, Postgres answers after some tries, and two databases are dirty
- **THEN** the command fails within seconds after the answer and names both databases, their versions, their services and the runbook, and the environment stays on
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_switching_on_names_a_dirty_database`

#### Scenario: Switching on waits for a migration that still runs

- **WHEN** a database has the dirty mark while its migration Job runs
- **THEN** the command asks again until the Job is done or was refused, and only a mark that stays is an error
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_switching_on_waits_for_a_migration_that_still_runs`

#### Scenario: A migration that ends between two questions is not dirty

- **WHEN** a database is read as dirty, and its migration Job ends and clears the mark before the Job is looked at
- **THEN** the database is read once more and is not called dirty; when it gives no answer then, it is not known
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_migration_that_ends_between_two_questions_is_not_dirty`

#### Scenario: Switching on names a database that gets dirty later

- **WHEN** the first looks find no dirty database, and later two services are not healthy, one with a dirty database and one whose database gives no answer
- **THEN** the error names the first with version and runbook and the second as not known, and no database of a healthy service
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_switching_on_names_a_database_that_gets_dirty_later`

#### Scenario: Switching on without an answer of Postgres names what is not healthy

- **WHEN** Postgres gives no answer until the time of the command is over
- **THEN** the command fails with the stores and services that are not healthy, and calls no database dirty
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_switching_on_without_an_answer_of_postgres_names_what_is_not_healthy`

### Requirement: A release takes a green build

`deploy.py` SHALL test and build nothing. A release of contexts to `dev` SHALL take the images that the newest green build in `ci/builds` of a commit in the history of the checkout holds for `dev`. When code of a service of the call changed after that build, or the build
misses an environment of the service, the call SHALL be refused before anything is written. Documents SHALL NOT count as a change. Uncommitted changes SHALL be refused, because a release publishes the settings of its commit. While `staging` is switched off, a build SHALL make no image of a web app for it; the other images carry the same tag under both names and SHALL be made for both. WHEN `staging` is on again, the next run of the workflow `ci` SHALL build the web apps that lack an image for it, and until then a promotion of them SHALL be refused with that step.

#### Scenario: A release without a green build is refused

- **WHEN** a service of the call has code that no green build holds
- **THEN** the call fails, names the context, the service and the workflow `ci`, tests nothing and writes nothing; a change of documents alone needs no new build
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_release_without_a_green_build_is_refused`

#### Scenario: After a failed release the same build is released again

- **WHEN** a release failed and is started again without a new commit
- **THEN** the same green build is released, and nothing is tested or built
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_after_a_failed_release_the_same_build_is_released_again`

#### Scenario: A file that moves away is a change

- **WHEN** a file moves from one service to another
- **THEN** both services need a new build
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_file_that_moves_away_is_a_change`

#### Scenario: A build of another branch does not count

- **WHEN** the newest build was made from a commit that is not in the history of the checkout
- **THEN** a release and the CI use the newest build that is, and its changes count from there
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_build_of_another_branch_does_not_count`

#### Scenario: A new environment needs a new build

- **WHEN** a service gets settings in one more environment
- **THEN** its last build does not count until the CI has built it for that environment too
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_new_environment_needs_a_new_build`

#### Scenario: A web app has no image for a staging that is off
- **WHEN** `staging` is off and a web app and a Go service changed, and later `staging` is switched on
- **THEN** the build holds the web app for `dev` only and the service for both, a second run builds nothing, a promotion of the web app is refused and names the step, and the next run after the switch builds the web app for both
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_web_app_has_no_image_for_a_staging_that_is_off`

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

### Requirement: The workflows hold no rule about a context

The workflows of `ci/agora` SHALL check out `main` and call `pipeline.py` or `deploy.py`; they SHALL hold no rule about a single context. The workflow
`ci` SHALL test and build on the runner `mac`; everything that writes to an environment SHALL run on the runner `mac-deploy`, one job at a time and in a checkout of its own, so that a form never waits for a build and two releases never
run at the same time. A form SHALL be one job that nothing cancels.
The form `switch` SHALL switch an environment on or off under the same rules.
The forms `deploy` and `rollback` SHALL accept further contexts for the same call as a text. Every field SHALL reach the command as an environment variable, and `deploy.py` SHALL refuse a name that is no context.

#### Scenario: A form offers exactly the contexts of the environment

- **WHEN** the lists of a form are compared with the settings of the environments
- **THEN** they are equal to all environments and to every context that runs in one of them, further contexts are an optional text, and every field reaches the command as an environment variable
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_form_offers_exactly_the_contexts_of_the_environment`

#### Scenario: The switch form offers every environment

- **WHEN** the form `switch` is read
- **THEN** it offers all environments, the values on and off as text, and passes both to `deploy.py` as environment variables
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_the_switch_form_offers_every_environment`

#### Scenario: Further contexts are checked names

- **WHEN** the text for further contexts holds names, nothing, an option, shell code or a path
- **THEN** the names join the context of the form without doubles, and everything that is no context is refused by name
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_further_contexts_are_checked_names`

#### Scenario: A merge starts the CI

- **WHEN** the workflow `ci` is read
- **THEN** it starts on a push to `main` and by hand for all changed contexts or for one, no run is in a group, because Gitea cancels a waiting run of a group and the runner takes one job at a time anyway, and its second job is an automatic run that starts also when a context is red, but not after a superseded build
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_merge_starts_the_ci`

#### Scenario: A form is one job that nothing cancels

- **WHEN** the workflows `deploy`, `rollback` and `switch` are read
- **THEN** each is one job without a concurrency group
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_form_is_one_job_that_nothing_cancels`

#### Scenario: CI and deploy never share a runner or a folder

- **WHEN** the workflows are read
- **THEN** only jobs on `mac-deploy` call `deploy.py` or `pipeline.py auto`, and each runner has one fixed folder for its checkout, because the Go cache depends on the path
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_ci_and_deploy_never_share_a_runner_or_a_folder`

### Requirement: Public hosts have a certificate of this machine

`cluster-up` SHALL make a certificate authority once, in `~/.config/agora/tls`, and a certificate signed by it for `<env>.localtest.me` and `*.<env>.localtest.me` of every environment folder. ingress-nginx SHALL serve it by default, so no release carries it.
The authority SHALL be able to sign names under `localtest.me` only. Its key SHALL be readable by the owner only and SHALL NOT reach the cluster. A new certificate SHALL be made only when an environment is added or the old one ends within 30 days.

#### Scenario: The certificate names the hosts of every environment

- **WHEN** a client that trusts the authority connects to a host of `dev` or `staging`, one that does not trust it connects to the same host, and one that does connects to a host of no environment
- **THEN** only the first is accepted
- **VERIFIED BY**: `tools/asdlc/tests/test_ingress_cert.py` `test_the_certificate_names_the_hosts_of_every_environment`

#### Scenario: A second run keeps the certificate

- **WHEN** the script runs twice
- **THEN** authority, certificate and keys are the same
- **VERIFIED BY**: `tools/asdlc/tests/test_ingress_cert.py` `test_a_second_run_keeps_the_certificate`

#### Scenario: A new environment gets a certificate of the same authority

- **WHEN** an environment folder is added and the script runs again
- **THEN** a new certificate names the hosts of the old and the new environments, and the authority is the same
- **VERIFIED BY**: `tools/asdlc/tests/test_ingress_cert.py` `test_a_new_environment_gets_a_certificate_of_the_same_authority`

#### Scenario: A certificate that ends soon is replaced

- **WHEN** the certificate ends in 10 days
- **THEN** the next run makes a new one of the same authority, and the run after that keeps it
- **VERIFIED BY**: `tools/asdlc/tests/test_ingress_cert.py` `test_a_certificate_that_ends_soon_is_replaced`

#### Scenario: The key of the authority stays on the machine

- **WHEN** the script has run
- **THEN** both keys are readable by the owner only, no key is printed, and no command to the cluster names the key of the authority
- **VERIFIED BY**: `tools/asdlc/tests/test_ingress_cert.py` `test_the_key_of_the_authority_stays_on_the_machine`

#### Scenario: The authority can sign only hosts of this machine

- **WHEN** the authority signs a certificate for a host under `localtest.me`, for another domain and for an IP address
- **THEN** a client that trusts the authority accepts only the first
- **VERIFIED BY**: `tools/asdlc/tests/test_ingress_cert.py` `test_the_authority_can_sign_only_hosts_of_this_machine`

#### Scenario: Half an authority is never replaced

- **WHEN** the key or the certificate of the authority is missing, or they do not belong together
- **THEN** the script fails, names the file and changes nothing; a certificate of the ingress that does not fit its key is made again
- **VERIFIED BY**: `tools/asdlc/tests/test_ingress_cert.py` `test_half_an_authority_is_never_replaced`, `test_a_key_that_does_not_belong_to_its_certificate_is_noticed`

#### Scenario: An old openssl is named

- **WHEN** the first `openssl` on the path is not OpenSSL 3 or later
- **THEN** the script fails and names what it needs and what it found
- **VERIFIED BY**: `tools/asdlc/tests/test_ingress_cert.py` `test_an_old_openssl_is_named`

#### Scenario: The ingress serves the certificate of this machine

- **WHEN** the cluster starts
- **THEN** the certificate is in the cluster before the ingress controller is applied, and the controller names it as its default
- **VERIFIED BY**: `tools/asdlc/tests/test_cluster.py` `test_the_ingress_serves_the_certificate_of_this_machine`

### Requirement: Dev has its own namespace, stores and Secrets

The environment `dev` SHALL run in the namespace `agora-dev` with its own stores and without the services of machine learning. A secret that
a service cannot start without SHALL be generated by `infra/cluster/env-secrets.sh <env>` when the cluster is created and before each release, in the Secrets that the chart and the stores read
(`<service>-env`, `<service>-migrate` and `postgres-passwords`), and SHALL NOT be in Git. An existing Secret SHALL keep its values; only a missing key is added.
`secrets.keys` of the service names the keys, and `secrets.extraKeys` in the settings of an environment adds more. A key that the script cannot generate SHALL stop it, with every such name,
before it creates a key of a service. The Secret of `identity` SHALL hold the seed of a first admin, with a password of its own in each environment.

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

#### Scenario: The admin seed is named by the environments only

- **WHEN** the settings of all environments are read
- **THEN** only `identity` names the keys of the seed, in each environment, and no shared service file names them
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_the_admin_seed_is_named_by_the_environments_only`

### Requirement: The browser of a buyer calls the gateway on the host of the buyer app

The session and the consent of a buyer are cookies of the host of the buyer app and SHALL NOT be sent to another host. So the ingress of `buyer` SHALL lead exactly `/api/track` and `/api/events/live` to `gateway`, and the buyer app of an environment SHALL be built with its own host as the
address that its browser code calls. Every other path of that host SHALL stay with the buyer app, and no other app SHALL get such a route.

#### Scenario: The buyer host leads the calls of the browser to the gateway

- **WHEN** the ingresses of an environment are rendered
- **THEN** the host of the buyer app leads the two paths to `gateway` and the rest to `buyer`, and the hosts of the other services lead only to themselves
- **VERIFIED BY**: `infra/gitops/tests/test_frontend_cookie_secure_manifests.py` `test_the_buyer_host_leads_the_calls_of_the_browser_to_the_gateway`

#### Scenario: Every address is the https host of its environment

- **WHEN** the build addresses of the four apps are read
- **THEN** the browser code of `buyer` calls the host of `buyer`, and that of `seller`, `admin` and `shipping` the host of `gateway`
- **VERIFIED BY**: `infra/gitops/tests/test_frontend_cookie_secure_manifests.py` `test_every_address_is_the_https_host_of_its_environment`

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

### Requirement: A merge releases the stores and contexts that it changed

After the CI of a merge, `pipeline.py auto <env>` SHALL release every `auto` context whose code or settings changed after the newest commit that was tried in that environment, one after
another. A context without a green build SHALL be named and left as it is, which is no error of this run, because the CI is red for it. A context whose new build has the images of its healthy release, and whose settings did not change, SHALL be named and not released. Lint rules of the contract (`contracts/buf.yaml`), tests and test data enter no image, so a change of them SHALL build nothing. A context that failed SHALL wait for a newer change, and one that was rolled back for a
change that is merged after the rollback. A release that was interrupted SHALL be started again. One context that fails
SHALL NOT keep another from its release, and SHALL make the run fail. `auto` SHALL be allowed for `dev` only. `platform` SHALL be released first when its stores changed, and nothing after it when it fails. One run that is not superseded SHALL be followed by one e2e of all contexts that it released and of those that an older run left untested ("A release to dev is followed by its e2e" of `release-e2e`, "dev takes the newest main").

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

#### Scenario: A file that enters no image builds nothing
- **WHEN** only `contracts/buf.yaml`, a Go, shell or TypeScript test or a file under `testdata/` changed
- **THEN** no image is built and nothing is released, while `contracts/buf.gen.yaml` and a `.proto` build every service that reads the contract
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_file_that_enters_no_image_builds_nothing`

#### Scenario: The same images are not released again
- **WHEN** a change of the contract gives one service a new image and the others the image that runs
- **THEN** only the context of that service is released and tested, and the others are named
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_build_with_the_same_images_is_not_released`

#### Scenario: The same images with new settings are released
- **WHEN** the images are the same but the settings changed, or the last release did not get healthy
- **THEN** the context is released
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_the_same_images_are_released_with_new_settings_or_after_a_release_that_did_not_end`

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

### Requirement: One older image of every service stays
After every automatic release the registry and the cluster SHALL keep, for each service of each environment, the image that runs, the image of one older healthy release and the image of the newest build, and SHALL delete the other images of this repository. A release, a promotion or a rollback whose image is not in the registry SHALL fail before it changes anything. When the registry does not answer, the command SHALL go on with a warning.

#### Scenario: The running image and one older one stay

- **WHEN** a service had four healthy releases and the images are cleaned
- **THEN** the images of the newest two stay in the registry and the older ones go
- **VERIFIED BY**: `tools/asdlc/tests/test_old_images.py` `test_the_running_image_and_one_older_one_stay`, `tools/asdlc/tests/test_old_images.py` `test_only_old_images_of_this_repository_go`

#### Scenario: The newest build waits for its release

- **WHEN** the CI built a service again and nobody released it yet
- **THEN** its image stays beside the running one and the older one
- **VERIFIED BY**: `tools/asdlc/tests/test_old_images.py` `test_the_newest_build_waits_for_its_release`

#### Scenario: A cleaned registry can still promote

- **WHEN** a release is healthy in dev and staging never ran it
- **THEN** the images that the same build made for staging stay
- **VERIFIED BY**: `tools/asdlc/tests/test_old_images.py` `test_a_release_of_dev_can_still_be_promoted`, `tools/asdlc/tests/test_old_images.py` `test_a_migration_image_from_a_build_that_was_never_healthy_can_be_promoted`

#### Scenario: Nothing is cleaned beside a build or without an answer

- **WHEN** a build or a release runs, the cluster does not answer, or no release is found
- **THEN** no image is deleted
- **VERIFIED BY**: `tools/asdlc/tests/test_old_images.py` `test_nothing_is_deleted_while_the_ci_builds`, `tools/asdlc/tests/test_old_images.py` `test_a_cluster_that_does_not_answer_deletes_nothing`, `tools/asdlc/tests/test_old_images.py` `test_without_releases_nothing_is_deleted`

#### Scenario: A release to a deleted image changes nothing

- **WHEN** a release or a rollback needs an image that is not in the registry
- **THEN** the command fails, names the image, and no release file changes
- **VERIFIED BY**: `tools/asdlc/tests/test_old_images.py` `test_a_release_whose_image_is_gone_is_refused`, `tools/asdlc/tests/test_old_images.py` `test_a_rollback_to_a_deleted_image_changes_nothing`, `tools/asdlc/tests/test_old_images.py` `test_a_service_without_a_database_can_go_back`

### Requirement: dev takes the newest main

When `refs/heads/main` of Gitea is another commit than the checkout, `pipeline.py ci` for all changed contexts and `pipeline.py auto` SHALL stop before the next context, without an error unless one happened before. A release that has begun SHALL end as usual. The e2e of an automatic run SHALL be cut in its parallel stage only. Every context that an automatic run released SHALL be tested by an e2e that ends, in this run or a later one. The forms, `deploy.py` by hand and a named context SHALL NOT stop.

#### Scenario: A build stops for a newer main

- **WHEN** `main` moves before, between or after the builds of a run
- **THEN** the build stops before the next context without an error and says so to the workflow
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_build_stops_for_a_newer_main`

#### Scenario: A superseded build starts no automatic run

- **WHEN** the workflow `ci` is read
- **THEN** the job `automatic` does not run after a superseded build, checks out the commit that `build` checked out (the commit of its own run when `build` was skipped), so a merge after the last context of the build stops it, and still cleans old images when it runs
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_superseded_build_starts_no_automatic_run`, `tools/asdlc/tests/test_pipeline.py` `test_the_automatic_run_checks_out_the_commit_that_was_built`, `tools/asdlc/tests/test_pipeline.py` `test_a_merge_after_the_build_stops_the_automatic_run`

#### Scenario: The next run tests what an older one released

- **WHEN** `main` moves before, between or after the releases of an automatic run
- **THEN** the run ends without an error and without an e2e, and the next one tests everything that both released
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_an_automatic_run_stops_for_a_newer_main_and_the_next_one_tests_what_it_released`

#### Scenario: A run with nothing to release tests what is remembered

- **WHEN** an automatic run has nothing to release and a context is listed as untested
- **THEN** its e2e runs, a context that no longer exists is dropped, and the list is empty
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_run_with_nothing_to_release_tests_what_is_remembered`

#### Scenario: An e2e that did not end is run again

- **WHEN** the e2e is interrupted, crashes or could not run
- **THEN** the contexts stay listed and the next run tests them
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_an_e2e_that_did_not_end_is_run_again`, `tools/asdlc/tests/test_release_e2e.py` `test_an_e2e_that_could_not_start_is_told_apart_from_a_red_one`

#### Scenario: A red e2e is not repeated

- **WHEN** the e2e of an automatic run is red
- **THEN** the run fails and the list is empty
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_red_e2e_is_not_repeated`

#### Scenario: No answer is no newer main

- **WHEN** Gitea does not answer, answers with an error or names the commit of the checkout
- **THEN** the run goes on
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_no_answer_and_the_same_commit_are_no_newer_main`

#### Scenario: A release by hand does not stop for main

- **WHEN** a context is built by name or released by hand
- **THEN** `main` is not asked
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_named_context_and_a_release_by_hand_do_not_stop_for_main`

#### Scenario: Only the parallel stage is cut

- **WHEN** `main` moves while the e2e runs
- **THEN** the parallel stage ends and the serial stage is not started, but a serial stage that runs is not cut
- **VERIFIED BY**: `tools/asdlc/tests/test_release_e2e.py` `test_only_the_parallel_stage_can_be_cut`, `tools/asdlc/tests/test_release_e2e.py` `test_a_stop_before_the_serial_stage_starts_none`

#### Scenario: A cut run ends with its children

- **WHEN** a stage is cut and its processes ignore the end signal
- **THEN** they are killed
- **VERIFIED BY**: `tools/asdlc/tests/test_release_e2e.py` `test_a_run_that_is_told_to_stop_ends_with_its_children`
