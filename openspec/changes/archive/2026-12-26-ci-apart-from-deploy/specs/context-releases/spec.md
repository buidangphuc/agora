## ADDED Requirements

### Requirement: A release takes a green build

`deploy.py` SHALL test and build nothing. A release of contexts to `dev` SHALL take the images that the newest green build in `ci/builds` of a commit in the history of the checkout holds for `dev`. When code of a service of the call changed after that build, or the build
misses an environment of the service, the call SHALL be refused before anything is written. Documents SHALL NOT count as a change. Uncommitted changes SHALL be refused, because a release publishes the settings of its commit.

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

### Requirement: Staging gets the build that is healthy in dev

One table in `tools/devenv/deploy.py` SHALL say which environment gets its releases from which one: `staging` from `dev`. There, `deploy.py <env> <context>...` SHALL take the newest healthy release of each
context in the source and write its commit, its `configRevision`, and the images that the CI built for this environment together with the ones that run in the source. A promotion without such a build SHALL be refused. It SHALL test nothing, build nothing and publish no settings, so that a setting changed on `main` changes nothing until the context
is released in the source again. The settings and Secrets that the promoted commit requires SHALL be checked before anything is written, and a refusal for a setting SHALL name that commit and the release in the source that is needed first.
While a rollback in the source is not healthy, the version it left SHALL NOT be promoted. The release SHALL be `pending`, then `healthy`, or the last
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
- **THEN** it starts on a push to `main` and by hand for all changed contexts or for one, no run is in a group, because Gitea cancels a waiting run of a group and the runner takes one job at a time anyway, and its second job is an automatic run that starts also when a context is red
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_merge_starts_the_ci`

#### Scenario: A form is one job that nothing cancels

- **WHEN** the workflows `deploy`, `rollback` and `switch` are read
- **THEN** each is one job without a concurrency group
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_form_is_one_job_that_nothing_cancels`

#### Scenario: CI and deploy never share a runner or a folder

- **WHEN** the workflows are read
- **THEN** only jobs on `mac-deploy` call `deploy.py` or `pipeline.py auto`, and each runner has one fixed folder for its checkout, because the Go cache depends on the path
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_ci_and_deploy_never_share_a_runner_or_a_folder`

## MODIFIED Requirements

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

### Requirement: A merge releases the contexts it changed

After the CI of a merge, `pipeline.py auto <env>` SHALL release every `auto` context whose code or settings changed after the newest commit that was tried in that environment, one after
another. A context without a green build SHALL be named and left as it is, which is no error of this run, because the CI is red for it. A context that failed SHALL wait for a newer change, and one that was rolled back for a
change that is merged after the rollback. A release that was interrupted SHALL be started again. One context that fails
SHALL NOT keep another from its release, and SHALL make the run fail.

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

#### Scenario: Nothing is released by itself

- **WHEN** the `ci.yaml` files of the repository are read
- **THEN** every context and `platform` are `manual` in every environment
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_nothing_is_released_by_itself`

### Requirement: Each context says how it is released

A context with settings in an environment SHALL have a `ci.yaml` beside its code with `auto` or `manual` for that environment. `staging` SHALL accept only `manual`. `platform` has no such file and SHALL be `manual`. The gate SHALL refuse a missing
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

- **WHEN** the gate runs its `repo` job
- **THEN** the check runs on the `ci.yaml` files of the repository and finds nothing
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_the_repository_passes_its_own_check`

### Requirement: Staging is the second environment

`staging` SHALL run the stores and the services of `dev`, in the namespace `agora-staging`, with `ENV` `staging`, its own hosts under `staging.localtest.me` and its own generated Secrets.
It SHALL have no seeded admin and no mock data, and its first state SHALL be off. The stores of every environment SHALL keep their data on claims.
No pod of an environment SHALL be able to use a Secret of another one.

#### Scenario: Staging is strict

- **WHEN** the services of `staging` are rendered
- **THEN** they are those of `dev`, every container and Job has `ENV` `staging`, none has mock data, reflection or a seed, and the first state is off
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_staging_is_strict_and_has_no_seed_and_no_mock_data`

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
- **THEN** no value of `staging` equals a value of `dev`, and `staging` has no key of the seed
- **VERIFIED BY**: `infra/gitops/tests/test_environments.py` `test_staging_shares_no_secret_with_dev`

#### Scenario: Staging is never released automatically

- **WHEN** a `ci.yaml` says `auto` for `staging`, or an automatic run is started for it
- **THEN** both are refused, and nothing is released
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_staging_is_never_released_automatically`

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

## REMOVED Requirements

### Requirement: A release tests and builds only what changed

**Reason**: The CI tests and builds, a release does neither.
**Migration**: `context-builds` holds the rules for tests and builds, and "A release takes a green build" the ones for a release.

### Requirement: Staging gets the release that is healthy in dev

**Reason**: A web app can be promoted now, so its scenario goes.
**Migration**: Use "Staging gets the build that is healthy in dev"; the other rules are unchanged.

### Requirement: The workflows only choose what to release

**Reason**: CI and deploy run on runners of their own, so a form stops nothing and is one job.
**Migration**: Use "The workflows hold no rule about a context".
