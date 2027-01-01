## MODIFIED Requirements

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
