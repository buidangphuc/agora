## ADDED Requirements

### Requirement: Staging gets the release that is healthy in dev

One table in `tools/devenv/deploy.py` SHALL say which environment gets its releases from which one: `staging` from `dev`. There, `deploy.py <env> <context>...` SHALL take the newest healthy release of each
context in the source and write its commit, `configRevision`, image tags and migration tags. It SHALL test nothing, build nothing and publish no settings, so that a setting changed on `main` changes nothing until the context
is released in the source again. The settings and Secrets that the promoted commit requires SHALL be checked before anything is written, and a refusal for a setting SHALL name that commit and the release in the source that is needed first.
While a rollback in the source is not healthy, the version it left SHALL NOT be promoted. The release SHALL be `pending`, then `healthy`, or the last
healthy releases SHALL come back as one commit, in which a context that was never healthy there loses its release file. `platform` SHALL be released from `main`, in a call of its own. A web app SHALL be refused, because its addresses are compiled in.

#### Scenario: A promotion copies the healthy release of dev

- **WHEN** a context is released to `staging`
- **THEN** its release file gets the commit, settings revision, image tags and migration tags of `dev`, first `pending` and then `healthy`; nothing is tested or built, and no other release file changes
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

#### Scenario: A web app is not promoted

- **WHEN** a web app has settings in `staging`
- **THEN** its promotion is refused with the reason
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_web_app_is_not_promoted`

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
and name the runbook. Before a release, a promotion or a rollback, in every environment, a dirty database of a service of the call SHALL stop the run with the same message, before the tests; in an environment that was off, as soon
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
- **THEN** a release, a promotion and a rollback stop with that reason, and nothing is tested, built or written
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

## MODIFIED Requirements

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

### Requirement: A release tests and builds only what changed

This requirement SHALL hold for every release except a promotion, which tests and builds nothing, takes the images of the promoted release and does not read uncommitted changes.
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

### Requirement: A context needs the stores of its environment

`deploy.py` SHALL refuse to release or roll back a context while the release `platform` of the environment is missing or its stores are not Healthy. In an environment that is on, the live Application decides:
a `pending` release, which a cancelled run can leave behind, SHALL be waited for and accepted when it is Healthy. In an environment that is off, the release file decides. The message SHALL name the
reason and the command that releases the stores. A call that releases `platform` too SHALL be accepted, except in an environment that receives promotions.

#### Scenario: A context is refused while the stores are not healthy

- **WHEN** the stores were never released, they are not Healthy, or their `pending` release does not get healthy
- **THEN** a deploy and a rollback of a context fail with the reason, and nothing is tested, built or written
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_context_is_refused_while_the_stores_are_not_healthy`

#### Scenario: A pending release of the stores counts when they are healthy

- **WHEN** a cancelled run left the release `platform` as `pending`, and its stores are Healthy or get so in time
- **THEN** a rollback of a context is done
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_pending_release_of_the_stores_counts_when_they_are_healthy`

### Requirement: The workflows only choose what to release

The workflows of `ci/agora` SHALL check out `main` and call `pipeline.py` or `deploy.py`; they SHALL hold no rule about a single context. A form SHALL stop a running
automatic run, SHALL release even when a later merge replaces its first job, and SHALL start an automatic run when it is done. A merge SHALL NOT stop a running release.
The form `switch` SHALL switch an environment on or off under the same rules.
The forms `deploy` and `rollback` SHALL accept further contexts for the same call as a text. Every field SHALL reach the command as an environment variable, and `deploy.py` SHALL refuse a name that is no context.

#### Scenario: A merge starts one automatic run

- **WHEN** the main workflow is read
- **THEN** it starts on a push to `main` and by hand, waits for a running automatic run, and names no context
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_merge_starts_one_automatic_run`

#### Scenario: A form stops the automatic run and is never lost

- **WHEN** the workflows `deploy`, `rollback` and `switch` are read
- **THEN** only their first job cancels the automatic run, the job that does the work always runs and belongs to no group, and the last job is an automatic run
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_form_stops_the_automatic_run_and_is_never_lost`

#### Scenario: A job works in the same folder each time

- **WHEN** the workflows are read
- **THEN** every job checks out into one fixed folder of the repository, because the Go cache depends on the path and a new folder each time compiles everything again
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_job_works_in_the_same_folder_each_time`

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
