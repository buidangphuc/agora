## ADDED Requirements

### Requirement: Each context says how it is released

A context with settings in an environment SHALL have a `ci.yaml` beside its code with `auto` or `manual` for that environment. The gate SHALL refuse a missing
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

### Requirement: A merge releases the contexts it changed

`pipeline.py auto <env>` SHALL release every `auto` context whose code or settings changed after the newest commit that was tried in that environment, one after
another. A context that failed SHALL wait for a newer change, and one that was rolled back for a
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

- **WHEN** the tests of one of two changed contexts fail
- **THEN** the other one is released, and the run fails and names the first one
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_one_failing_context_does_not_stop_the_others`

#### Scenario: Without the environment nothing is released

- **WHEN** the cluster is off or does not run the environment
- **THEN** an automatic run says so and ends without an error, a deploy or rollback fails, and nothing is tested, built or written
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_without_the_environment_nothing_is_released`

### Requirement: The workflows only choose what to release

The workflows of `ci/agora` SHALL check out `main` and call `pipeline.py` or `deploy.py`; they SHALL hold no rule about a single context. A form SHALL stop a running
automatic run, SHALL release even when a later merge replaces its first job, and SHALL start an automatic run when it is done. A merge SHALL NOT stop a running release.

#### Scenario: A merge starts one automatic run

- **WHEN** the main workflow is read
- **THEN** it starts on a push to `main` and by hand, waits for a running automatic run, and names no context
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_merge_starts_one_automatic_run`

#### Scenario: A form stops the automatic run and is never lost

- **WHEN** the workflows `deploy` and `rollback` are read
- **THEN** only their first job cancels the automatic run, the release job always runs and belongs to no group, and the last job is an automatic run
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_form_stops_the_automatic_run_and_is_never_lost`

#### Scenario: A job works in the same folder each time

- **WHEN** the workflows are read
- **THEN** every job checks out into one fixed folder of the repository, because the Go cache depends on the path and a new folder each time compiles everything again
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_job_works_in_the_same_folder_each_time`

#### Scenario: A form offers exactly the contexts of the environment

- **WHEN** the lists of a form are compared with the settings of the environment
- **THEN** they are equal, and no error can come from a field, because it reaches the command as an environment variable
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_form_offers_exactly_the_contexts_of_the_environment`

## MODIFIED Requirements

### Requirement: A context can be rolled back

`deploy.py <env> <context>... --rollback` SHALL write the healthy release before the current one, with its images and settings, without a test or a build, and
SHALL keep the newest migration image. It SHALL change nothing when a context has no such release. Releases from before the release file was removed SHALL NOT count.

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
