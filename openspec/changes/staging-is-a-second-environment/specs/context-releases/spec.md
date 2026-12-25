## ADDED Requirements

### Requirement: One file in Git switches an environment on and off

`envs/<env>/state.yaml` in `ci/gitops` SHALL be the only switch of an environment. The repository holds only its first value: publishing SHALL keep the value in Gitea, and the file SHALL NOT count as a setting.
`deploy.py <env> --running on|off` SHALL commit the value and wait: for `on` until every released store and service is Healthy, for `off` until no pod runs. It SHALL NOT scale anything itself.
`off` SHALL be refused, in the same write, while a release of the environment is `pending`. A release that is written back after a failure SHALL be `pending` until it runs.
A deploy or a rollback to an environment that is off SHALL switch it on and wait for its stores before it writes the release, unless it releases the stores themselves; the environment stays on after that. It SHALL wait for the stores in the same way when somebody else switched the environment on during its tests and builds.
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

- **WHEN** the environment was off when a deploy started, and somebody switched it on during the tests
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

- **WHEN** somebody switches the environment off while an automatic run tests a context
- **THEN** the environment stays off, neither this context nor a later one is released, and the run ends without an error
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_an_automatic_run_does_not_switch_an_environment_on_again`

### Requirement: Staging is the second environment

`staging` SHALL run the stores and the services of `dev` except `admin`, in the namespace `agora-staging`, with `ENV` `staging`, its own hosts under `staging.localtest.me` and its own generated Secrets.
It SHALL have no seeded admin and no mock data, and its first state SHALL be off. The stores of every environment SHALL keep their data on claims.
No pod of an environment SHALL be able to use a Secret of another one.

#### Scenario: Staging is strict

- **WHEN** the services of `staging` are rendered
- **THEN** they are those of `dev` without `admin`, every container and Job has `ENV` `staging`, none has mock data, reflection or a seed, and the first state is off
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

### Requirement: The settings that a version requires are checked first

For every environment and every Go service in it, each key that the code requires there SHALL be a plain setting with a value or be named in `secrets.keys` or `secrets.extraKeys`. The keys that only the strict mode
requires SHALL count when `ENV` is strict. The repository suite SHALL check all environments, and `deploy.py` SHALL check the services of the call before it creates a Secret, tests or builds; both SHALL name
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
- **THEN** the run names the service and the key, and no Secret, test, build or commit is made
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_missing_setting_stops_the_release`

### Requirement: A context needs the stores of its environment

`deploy.py` SHALL refuse to release or roll back a context while the release `platform` of the environment is missing or its stores are not Healthy. In an environment that is on, the live Application decides:
a `pending` release, which a cancelled run can leave behind, SHALL be waited for and accepted when it is Healthy. In an environment that is off, the release file decides. The message SHALL name the
reason and the command that releases the stores. A call that releases `platform` too SHALL be accepted.

#### Scenario: A context is refused while the stores are not healthy

- **WHEN** the stores were never released, they are not Healthy, or their `pending` release does not get healthy
- **THEN** a deploy and a rollback of a context fail with the reason, and nothing is tested, built or written
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_context_is_refused_while_the_stores_are_not_healthy`

#### Scenario: A pending release of the stores counts when they are healthy

- **WHEN** a cancelled run left the release `platform` as `pending`, and its stores are Healthy or get so in time
- **THEN** a rollback of a context is done
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_pending_release_of_the_stores_counts_when_they_are_healthy`

## MODIFIED Requirements

### Requirement: Each context says how it is released

A context with settings in an environment SHALL have a `ci.yaml` beside its code with `auto` or `manual` for that environment. `staging` SHALL accept only `manual`. The gate SHALL refuse a missing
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

### Requirement: The workflows only choose what to release

The workflows of `ci/agora` SHALL check out `main` and call `pipeline.py` or `deploy.py`; they SHALL hold no rule about a single context. A form SHALL stop a running
automatic run, SHALL release even when a later merge replaces its first job, and SHALL start an automatic run when it is done. A merge SHALL NOT stop a running release.
The form `switch` SHALL switch an environment on or off under the same rules.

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
- **THEN** they are equal to all environments and to every context that runs in one of them, and no error can come from a field, because it reaches the command as an environment variable
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_a_form_offers_exactly_the_contexts_of_the_environment`

#### Scenario: The switch form offers every environment

- **WHEN** the form `switch` is read
- **THEN** it offers all environments, the values on and off as text, and passes both to `deploy.py` as environment variables
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_the_switch_form_offers_every_environment`
