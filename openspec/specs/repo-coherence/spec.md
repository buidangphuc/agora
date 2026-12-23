# repo-coherence Specification

## Purpose
Defines the workspace consistency checks `scripts/repo_doctor.py` enforces across the `team-*` and `platform-*`
directories, so documentation, configuration and code cannot silently drift apart.

## Requirements

### Requirement: Documented env vars are used by the code

`scripts/repo_doctor.py` SHALL report, for each `team-*` and `platform-*` directory, every env var documented in that
directory's `README.md` env table but referenced by none of its source files, naming the directory and the variable,
and SHALL exit non-zero when it finds one. Generated, vendored and dependency directories SHALL be ignored.

#### Scenario: An undocumented-in-code env var fails the doctor

- **WHEN** `repo_doctor` runs on a copy of the workspace whose `team-referral/README.md` env table gains the row
  `E2E_GHOST_SETTING`
- **THEN** it exits non-zero and names `team-referral` and `E2E_GHOST_SETTING`
- **VERIFIED BY**: `scripts/asdlc/tests/test_repo_doctor.py` `test_readme_env_var_that_no_code_reads_fails_the_doctor`

#### Scenario: The real workspace passes the env check

- **WHEN** `repo_doctor` runs on the workspace
- **THEN** it reports no undocumented-in-code env var
- **VERIFIED BY**: `scripts/asdlc/tests/test_repo_doctor.py` `test_real_workspace_documents_only_env_vars_the_code_reads`

### Requirement: Every unit has one place in the context map

`scripts/repo_doctor.py` SHALL compare the workspace with `units.yaml` and SHALL exit non-zero when a directory is not
listed, when a listed unit has no directory, when a `FEATURES.yaml` lies outside the listed units, when a unit is listed
twice, when the file is missing, when a call or a spec in it names an unknown unit or spec, or when the port, database,
image or cluster kind of a unit differs from compose, the database list or `platform-gitops`.

#### Scenario: A unit without a context fails the doctor

- **WHEN** `repo_doctor` runs on a workspace with a directory `platform-ghost` that `units.yaml` does not list
- **THEN** it exits non-zero and names `platform-ghost` and `units.yaml`
- **VERIFIED BY**: `scripts/asdlc/tests/test_repo_doctor.py` `test_unit_without_a_context_fails_the_doctor`

#### Scenario: A missing context map fails the doctor

- **WHEN** `repo_doctor` runs on a workspace without `units.yaml`
- **THEN** it exits non-zero and names the missing file
- **VERIFIED BY**: `scripts/asdlc/tests/test_repo_doctor.py` `test_missing_context_map_fails_the_doctor`

#### Scenario: A map entry that names something unknown fails the doctor

- **WHEN** `units.yaml` declares a call with `team-ghost`, maps a spec to `team-ghost`, maps a spec that does not exist, or lists `team-order` twice
- **THEN** `repo_doctor` exits non-zero and names the wrong entry
- **VERIFIED BY**: `scripts/asdlc/tests/test_repo_doctor.py` `test_map_entry_naming_an_unknown_unit_fails_the_doctor`, `test_unit_listed_in_two_contexts_fails_the_doctor`, `test_spec_mapping_without_a_spec_fails_the_doctor`

#### Scenario: The real workspace matches the context map

- **WHEN** `repo_doctor` runs on the workspace
- **THEN** it exits zero and prints no line about `units.yaml`
- **VERIFIED BY**: `scripts/asdlc/tests/test_repo_doctor.py` `test_real_workspace_matches_the_context_map`

#### Scenario: A listed unit without a directory fails the doctor

- **WHEN** `units.yaml` lists `team-order` and the directory `team-order` does not exist
- **THEN** `repo_doctor` exits non-zero and names `team-order` and `units.yaml`
- **VERIFIED BY**: `scripts/asdlc/tests/test_repo_doctor.py` `test_unit_without_a_directory_fails_the_doctor`

#### Scenario: A manifest outside the listed units fails the doctor

- **WHEN** `team-order/nested/FEATURES.yaml` exists and `units.yaml` lists no unit at `team-order/nested`
- **THEN** `repo_doctor` exits non-zero and names `team-order/nested` and `FEATURES.yaml`
- **VERIFIED BY**: `scripts/asdlc/tests/test_repo_doctor.py` `test_features_file_outside_the_map_fails_the_doctor`

#### Scenario: A map that disagrees with the deployment fails the doctor

- **WHEN** `units.yaml` gives `team-order` a port, database, runtime name, image or cluster kind that compose or `platform-gitops` does not use
- **THEN** `repo_doctor` exits non-zero and names `team-order` and the wrong value
- **VERIFIED BY**: `scripts/asdlc/tests/test_repo_doctor.py` `test_map_that_disagrees_with_the_deployment_fails_the_doctor`

### Requirement: Counts stay at or above a committed floor

`scripts/units.py --check` SHALL exit non-zero when the number of units, manifests, features of a status, compose services
or codegen files is under the number in `scripts/asdlc/floor.yaml`, or when that file or one of its numbers is missing.

#### Scenario: A count under the floor fails the check

- **WHEN** `scripts/asdlc/floor.yaml` holds a higher number of units, manifests, compose services, codegen files or automated features than the workspace has
- **THEN** the check reports the count, its floor and the floor file
- **VERIFIED BY**: `scripts/asdlc/tests/test_units.py` `test_a_count_under_the_floor_fails`, `test_a_feature_count_under_the_floor_fails`

#### Scenario: A missing floor fails the check

- **WHEN** `scripts/asdlc/floor.yaml` does not exist, or has no number for the manifests
- **THEN** the check fails and names what is missing
- **VERIFIED BY**: `scripts/asdlc/tests/test_units.py` `test_a_missing_floor_file_or_floor_fails`

### Requirement: Synchronous calls between units are declared

`scripts/repo_doctor.py` SHALL exit non-zero when `docker-compose.services.yaml` gives a unit an address setting
(`*_ADDR` or `*_URL`) of another unit and `units.yaml` does not declare that call, when an `UPSTREAM_*_ADDR` names no
unit, when `team-ai` code reads an `*_ADDR` setting that no declared `team-ai` call names, or when the default of an
`*_ADDR` or `*_URL` setting in `team-ai` code names a unit that `team-ai` has no declared call to. An `*_ADDR` whose only
defaults are a port without a host, such as `:9464`, is a bind address and SHALL be ignored. It SHALL print a warning, without failing, for a declared call whose setting is used neither by compose nor by the caller's code.

#### Scenario: An undeclared upstream in compose fails the doctor

- **WHEN** `team-chat` gains `UPSTREAM_PAYMENT_ADDR=team-payment-svc:50056`, or the `team-search` indexer gains an address of `team-order`
- **THEN** `repo_doctor` exits non-zero and names the caller, the callee and the setting
- **VERIFIED BY**: `scripts/asdlc/tests/test_repo_doctor.py` `test_undeclared_compose_upstream_fails_the_doctor`

#### Scenario: An upstream that names no unit fails the doctor

- **WHEN** `team-chat` gains `UPSTREAM_GHOST_ADDR=team-ghost-svc:50099`
- **THEN** `repo_doctor` exits non-zero and names `team-chat` and `UPSTREAM_GHOST_ADDR`
- **VERIFIED BY**: `scripts/asdlc/tests/test_repo_doctor.py` `test_upstream_that_names_no_unit_fails_the_doctor`

#### Scenario: An undeclared team-ai upstream fails the doctor

- **WHEN** `team-ai` gains `ASSISTANT_ORDER_ADDR`, once in compose with an address of `team-order` and once as a Python setting, or a Python setting `ASSISTANT_ORDER_URL` with the default `http://team-order-svc:50055`
- **THEN** `repo_doctor` exits non-zero in each case and names `team-ai` and the setting
- **VERIFIED BY**: `scripts/asdlc/tests/test_repo_doctor.py` `test_undeclared_team_ai_compose_upstream_fails_the_doctor`, `test_undeclared_team_ai_code_upstream_fails_the_doctor`

#### Scenario: A team-ai bind address passes the doctor

- **WHEN** `team-ai` code gains the setting `METRICS_ADDR` with the default `:9464`
- **THEN** `repo_doctor` exits zero
- **VERIFIED BY**: `scripts/asdlc/tests/test_repo_doctor.py` `test_team_ai_setting_that_calls_no_undeclared_unit_passes_the_doctor`

#### Scenario: A declared call nobody uses is reported

- **WHEN** `units.yaml` declares a call from `team-referral` to `team-audit` that neither compose nor `team-referral` code uses
- **THEN** `repo_doctor` prints a warning naming both units and the setting, and exits zero
- **VERIFIED BY**: `scripts/asdlc/tests/test_repo_doctor.py` `test_declared_call_nobody_uses_is_reported`

### Requirement: The local gate compares with a base that exists

`scripts/asdlc/ci_local.sh` SHALL compare with `BASE`, `origin/main` by default. When `BASE` does not name a commit it SHALL exit 2 before any job runs, so that a missing base never reads as "nothing changed". The `proto` job SHALL accept any ref, including a remote-tracking branch.

#### Scenario: An unknown base stops the local gate
- **WHEN** the gate runs with `BASE=no-such-ref`
- **THEN** it exits 2, names the ref on stderr and runs no job
- **VERIFIED BY**: `scripts/asdlc/tests/test_ci_local.py` `test_an_unknown_base_fails_before_any_job`

#### Scenario: The local gate defaults to origin/main
- **WHEN** the gate runs without `BASE`, first in a clone without `origin/main` and then in one with it
- **THEN** the first run exits 2 and names `origin/main`, and the second reports `base=origin/main`
- **VERIFIED BY**: `scripts/asdlc/tests/test_ci_local.py` `test_the_default_base_is_origin_main`

#### Scenario: The proto job finds a breaking change against origin/main
- **WHEN** a field of a message is deleted after the commit that `origin/main` names, and the `proto` job runs
- **THEN** the job fails and names the deleted field
- **VERIFIED BY**: `scripts/asdlc/tests/test_ci_local.py` `test_the_proto_job_compares_with_a_remote_tracking_base`
