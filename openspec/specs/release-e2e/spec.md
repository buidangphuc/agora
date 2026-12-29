# release-e2e Specification

## Purpose
How the e2e of a promotion decides whether a release in `staging` counts as healthy, and which scenarios belong to it.

## Requirements

### Requirement: A promotion is healthy after its e2e

A promotion to `staging` SHALL run e2e after ArgoCD runs exactly the released version and before the release counts as `healthy`. The scenarios SHALL come from the newest promoted commit and SHALL reach the environment through its public https hosts, with the certificate authority of this machine.
A red scenario SHALL be run once more, alone; when it stays red, the last healthy releases SHALL come back as one commit and the run SHALL fail with the names of the scenarios. The restored version SHALL NOT be tested again. A run without an answer of the environment, without a scenario, or longer than 20 minutes SHALL count as red, and its processes SHALL end.
A rollback and a release of `platform` SHALL run no e2e. The password of the seeded admin SHALL reach the tests through the environment only.

#### Scenario: A promotion is healthy after its e2e

- **WHEN** two contexts are promoted, then one of them again, then a rollback and a release of the stores follow
- **THEN** each promotion runs one e2e while its release is `pending`, and is `healthy` after it; the rollback and the stores run none
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_promotion_is_healthy_after_its_e2e`

#### Scenario: A red e2e brings the last healthy release back

- **WHEN** the e2e of a promoted group stays red
- **THEN** one commit restores every context of the group, the new migration images stay, and the run fails with the scenarios
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_red_e2e_brings_the_last_healthy_release_back`

#### Scenario: An e2e that could not run is red

- **WHEN** the e2e ends with an error of its own, such as a missing certificate or a failed kubectl
- **THEN** the last healthy releases come back, and the reason names the error
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_an_e2e_that_could_not_run_is_red`

#### Scenario: A release that changed during the e2e is left alone

- **WHEN** somebody rolls the context back while its e2e runs
- **THEN** the promotion fails and writes nothing, whatever the e2e says
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_release_that_changed_during_the_e2e_is_left_alone`

#### Scenario: What a killed run left behind ends

- **WHEN** an earlier run was killed and its tests still run
- **THEN** the next e2e ends them first, and ends no other process
- **VERIFIED BY**: `tools/asdlc/tests/test_release_e2e.py` `test_what_a_killed_run_left_behind_ends`

#### Scenario: A red e2e of an unchanged release is not healthy

- **WHEN** a release that equals the last healthy one gets a red e2e
- **THEN** it stays `pending`, because there is nothing to go back to, and a later green run makes it `healthy`
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_red_e2e_of_an_unchanged_release_is_not_healthy`

#### Scenario: A red e2e of a first release removes it

- **WHEN** a context that was never healthy in `staging` gets a red e2e
- **THEN** its release file is removed and other contexts can still be promoted
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_red_e2e_of_a_first_release_removes_it`

#### Scenario: The e2e asks for the scenarios of the release

- **WHEN** the e2e of two services starts
- **THEN** pytest gets the released and the running services, first the parallel and then the serial scenarios, and the password is in no argument
- **VERIFIED BY**: `tools/asdlc/tests/test_release_e2e.py` `test_the_e2e_asks_for_the_scenarios_of_the_release`

#### Scenario: A red scenario is run once more

- **WHEN** a scenario is red and then green
- **THEN** the release is green, and the log names the scenario that needed the second run
- **VERIFIED BY**: `tools/asdlc/tests/test_release_e2e.py` `test_a_red_scenario_is_run_once_more`

#### Scenario: A red result is named

- **WHEN** the second run is red, the time is over, no scenario ran, or pytest itself failed
- **THEN** the reason says which
- **VERIFIED BY**: `tools/asdlc/tests/test_release_e2e.py` `test_a_red_result_is_named`

#### Scenario: An environment that does not answer is red

- **WHEN** the gateway does not answer a login quickly
- **THEN** no scenario starts and the reason names the address
- **VERIFIED BY**: `tools/asdlc/tests/test_release_e2e.py` `test_an_environment_that_does_not_answer_is_red`

#### Scenario: The settings come from the environment folder

- **WHEN** the settings of the tests are read for `staging` and for `dev`
- **THEN** hosts and time windows are those of the folder of the environment
- **VERIFIED BY**: `tools/asdlc/tests/test_release_e2e.py` `test_the_settings_come_from_the_environment_folder`

#### Scenario: A run that takes too long ends with its children

- **WHEN** a run is over its limit
- **THEN** the process and its children end
- **VERIFIED BY**: `tools/asdlc/tests/test_release_e2e.py` `test_a_run_that_takes_too_long_ends_with_its_children`

#### Scenario: The newest commit of a group is tested

- **WHEN** the contexts of a call come from different commits
- **THEN** the scenarios of the newest one run
- **VERIFIED BY**: `tools/asdlc/tests/test_release_e2e.py` `test_the_newest_commit_of_a_group_is_tested`

### Requirement: A release runs the scenarios it touches

A scenario SHALL belong to a release when a `FEATURES.yaml` entry that covers it sits in a released unit or names it under `services`. `services` SHALL name the units whose behaviour the scenario checks, not those that only prepare it. A release of `gateway` SHALL run every scenario, and the `@smoke` scenarios SHALL always run. `@ops` scenarios SHALL never run there.
A scenario that names a service that does not run in the environment, or that is listed in `e2e/not-on-the-cluster.yaml`, SHALL be left out, and the log SHALL give the reason.

#### Scenario: A scenario belongs to the units that own it or that it names

- **WHEN** order or payment is released
- **THEN** the scenarios of its own entries, of entries that name it under services, and the smoke scenarios are chosen
- **VERIFIED BY**: `tools/asdlc/tests/test_release_scenarios.py` `test_a_scenario_belongs_to_the_units_that_own_it_or_that_it_names`

#### Scenario: The gateway runs everything but the operations suite

- **WHEN** gateway is released
- **THEN** every scenario without @ops is chosen or left out with a reason
- **VERIFIED BY**: `tools/asdlc/tests/test_release_scenarios.py` `test_the_gateway_runs_everything_but_the_operations_suite`

#### Scenario: A scenario is left out with its reason

- **WHEN** a scenario of the release is on the list or names a unit that does not run in the environment
- **THEN** it is not chosen and its reason is given, such as 'eval does not run there'
- **VERIFIED BY**: `tools/asdlc/tests/test_release_scenarios.py` `test_a_scenario_is_left_out_with_its_reason`

#### Scenario: An older tree without the list

- **WHEN** the released commit has no e2e/not-on-the-cluster.yaml
- **THEN** no scenario is left out by name
- **VERIFIED BY**: `tools/asdlc/tests/test_release_scenarios.py` `test_a_tree_without_the_list_leaves_nothing_out_by_name`

#### Scenario: An unknown service is refused

- **WHEN** a released name is no unit of units.yaml
- **THEN** the selection stops and names it
- **VERIFIED BY**: `tools/asdlc/tests/test_release_scenarios.py` `test_a_service_that_is_no_unit_is_refused`

#### Scenario: Pytest runs the scenarios of the release and names the others

- **WHEN** pytest runs with the plugin, with and without xdist workers
- **THEN** only the chosen scenarios run, outlines included, and the count and each left-out scenario are printed once
- **VERIFIED BY**: `tools/asdlc/tests/test_release_scenarios.py` `test_pytest_runs_the_scenarios_of_the_release_and_names_the_others`

#### Scenario: Pytest fails when nothing is chosen

- **WHEN** no scenario is left for the release
- **THEN** pytest ends with a usage error that says so
- **VERIFIED BY**: `tools/asdlc/tests/test_release_scenarios.py` `test_pytest_fails_when_nothing_is_chosen`

#### Scenario: Pytest without a release

- **WHEN** the plugin is loaded without --release
- **THEN** every scenario runs
- **VERIFIED BY**: `tools/asdlc/tests/test_release_scenarios.py` `test_pytest_without_a_release_runs_everything`

#### Scenario: The smoke scenarios of the real tree run on the cluster

- **WHEN** the services of the cluster run, without eval and modelserve
- **THEN** all smoke scenarios are chosen and only eval and modelserve are named as absent
- **VERIFIED BY**: `tools/asdlc/tests/test_release_scenarios.py` `test_a_file_of_the_list_exists_for_the_real_tree_and_its_smoke_runs_without_modelserve`

### Requirement: Every scenario has an owner

The check of the feature manifests SHALL fail for a scenario outside `@ops` without an entry, for a covered entry of an app that names no backend unit and does not say `no_backend`, and for a line of `e2e/not-on-the-cluster.yaml` without a real scenario or a reason. It SHALL print the number of scenarios of each release.

#### Scenario: A scenario outside @ops needs an owner

- **WHEN** no FEATURES.yaml entry covers it
- **THEN** the strict check fails and names it
- **VERIFIED BY**: `e2e/scripts/tests/test_features_owners.py` `test_a_scenario_outside_the_operations_suite_needs_an_owner`

#### Scenario: An entry of an app names a backend

- **WHEN** a covered app entry names only apps, the gateway or things that are no unit
- **THEN** the strict check fails and names it, unless the entry sets no_backend
- **VERIFIED BY**: `e2e/scripts/tests/test_features_owners.py` `test_an_entry_of_an_app_names_a_backend_besides_the_gateway`

#### Scenario: A line of the list names a scenario and a reason

- **WHEN** a line of not-on-the-cluster.yaml names no scenario or has no reason
- **THEN** the strict check fails and names it
- **VERIFIED BY**: `e2e/scripts/tests/test_features_owners.py` `test_a_line_of_the_list_names_a_scenario_and_a_reason`

#### Scenario: Scenarios per context are counted

- **WHEN** features.py runs
- **THEN** every context and app has a count above 0, and edge has the highest
- **VERIFIED BY**: `e2e/scripts/tests/test_features_owners.py` `test_the_counts_name_every_context_and_app`

### Requirement: A release to dev is followed by its e2e

After the released contexts are healthy in `dev`, `deploy.py` SHALL run the same e2e against `dev`: the scenarios of the released services, chosen and repeated as for a promotion. A red e2e, or one that could not run, SHALL make the run fail with the names of the scenarios. The release SHALL stay in `dev` and stay `healthy`; it is fixed with a new release. `dev` SHALL have the raised rate limits and the short time windows that the scenarios need. A rollback, a release of `platform` and a run during which `dev` was switched off SHALL run no e2e.

#### Scenario: A release to dev has one e2e of its contexts

- **WHEN** the stores and two contexts are released, then the stores alone, then one context, then it is rolled back
- **THEN** each release of contexts has one e2e after it is healthy, and the stores and the rollback have none
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_release_to_dev_is_followed_by_one_e2e_of_its_contexts`

#### Scenario: A red e2e keeps the release

- **WHEN** the e2e of a release in `dev` is red
- **THEN** the run fails with the scenarios, and the new release stays in `dev` as `healthy`
- **VERIFIED BY**: `tools/asdlc/tests/test_deploy.py` `test_a_red_e2e_in_dev_keeps_the_release`

#### Scenario: No e2e after dev is switched off

- **WHEN** `dev` is switched off between two releases of an automatic run
- **THEN** the run ends without an e2e
- **VERIFIED BY**: `tools/asdlc/tests/test_pipeline.py` `test_an_automatic_run_ends_when_the_environment_goes_off_between_two_contexts`
