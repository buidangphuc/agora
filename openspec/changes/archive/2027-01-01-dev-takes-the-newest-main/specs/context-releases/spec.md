## ADDED Requirements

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

## MODIFIED Requirements

### Requirement: A merge releases the stores and contexts that it changed

After the CI of a merge, `pipeline.py auto <env>` SHALL release every `auto` context whose code or settings changed after the newest commit that was tried in that environment, one after
another. A context without a green build SHALL be named and left as it is, which is no error of this run, because the CI is red for it. A context that failed SHALL wait for a newer change, and one that was rolled back for a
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
