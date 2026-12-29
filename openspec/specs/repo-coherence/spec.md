# repo-coherence Specification

## Purpose
Defines the workspace consistency checks `tools/asdlc/repo_doctor.py` enforces across the units of `units.yaml`,
so documentation, configuration and code cannot silently drift apart.

## Requirements

### Requirement: Documented env vars are used by the code

`tools/asdlc/repo_doctor.py` SHALL report, for each unit of `units.yaml`, every env var documented in that
directory's `README.md` env table but referenced by none of its source files, naming the directory and the variable,
and SHALL exit non-zero when it finds one. Generated, vendored and dependency directories SHALL be ignored.

#### Scenario: An undocumented-in-code env var fails the doctor

- **WHEN** `repo_doctor` runs on a copy of the workspace whose `contexts/growth/referral/README.md` env table gains the row
  `E2E_GHOST_SETTING`
- **THEN** it exits non-zero and names `referral` and `E2E_GHOST_SETTING`
- **VERIFIED BY**: `tools/asdlc/tests/test_repo_doctor.py` `test_readme_env_var_that_no_code_reads_fails_the_doctor`

#### Scenario: The real workspace passes the env check

- **WHEN** `repo_doctor` runs on the workspace
- **THEN** it reports no undocumented-in-code env var
- **VERIFIED BY**: `tools/asdlc/tests/test_repo_doctor.py` `test_real_workspace_documents_only_env_vars_the_code_reads`

### Requirement: Every unit has one place in the context map

`tools/asdlc/repo_doctor.py` SHALL compare the workspace with `units.yaml` and SHALL exit non-zero when a directory is not
listed, when a listed unit has no directory, when a `FEATURES.yaml` lies outside the listed units, when a unit is listed
twice, when the file is missing, when a call or a spec in it names an unknown unit or spec, or when the port, database,
image or cluster kind of a unit differs from compose, the database list or `gitops`.

#### Scenario: A unit without a context fails the doctor

- **WHEN** `repo_doctor` runs on a workspace with a directory `platform-ghost` that `units.yaml` does not list
- **THEN** it exits non-zero and names `platform-ghost` and `units.yaml`
- **VERIFIED BY**: `tools/asdlc/tests/test_repo_doctor.py` `test_unit_without_a_context_fails_the_doctor`

#### Scenario: A missing context map fails the doctor

- **WHEN** `repo_doctor` runs on a workspace without `units.yaml`
- **THEN** it exits non-zero and names the missing file
- **VERIFIED BY**: `tools/asdlc/tests/test_repo_doctor.py` `test_missing_context_map_fails_the_doctor`

#### Scenario: A map entry that names something unknown fails the doctor

- **WHEN** `units.yaml` declares a call with `team-ghost`, maps a spec to `team-ghost`, maps a spec that does not exist, or lists `order` twice
- **THEN** `repo_doctor` exits non-zero and names the wrong entry
- **VERIFIED BY**: `tools/asdlc/tests/test_repo_doctor.py` `test_map_entry_naming_an_unknown_unit_fails_the_doctor`, `test_unit_listed_in_two_contexts_fails_the_doctor`, `test_spec_mapping_without_a_spec_fails_the_doctor`

#### Scenario: The real workspace matches the context map

- **WHEN** `repo_doctor` runs on the workspace
- **THEN** it exits zero and prints no line about `units.yaml`
- **VERIFIED BY**: `tools/asdlc/tests/test_repo_doctor.py` `test_real_workspace_matches_the_context_map`

#### Scenario: A listed unit without a directory fails the doctor

- **WHEN** `units.yaml` lists `order` and the directory `order` does not exist
- **THEN** `repo_doctor` exits non-zero and names `order` and `units.yaml`
- **VERIFIED BY**: `tools/asdlc/tests/test_repo_doctor.py` `test_unit_without_a_directory_fails_the_doctor`

#### Scenario: A manifest outside the listed units fails the doctor

- **WHEN** `contexts/ordering/order/nested/FEATURES.yaml` exists and `units.yaml` lists no unit at `contexts/ordering/order/nested`
- **THEN** `repo_doctor` exits non-zero and names `contexts/ordering/order/nested` and `FEATURES.yaml`
- **VERIFIED BY**: `tools/asdlc/tests/test_repo_doctor.py` `test_features_file_outside_the_map_fails_the_doctor`

#### Scenario: A map that disagrees with the deployment fails the doctor

- **WHEN** `units.yaml` gives `order` a port, database, runtime name, image or cluster kind that compose or `gitops` does not use
- **THEN** `repo_doctor` exits non-zero and names `order` and the wrong value
- **VERIFIED BY**: `tools/asdlc/tests/test_repo_doctor.py` `test_map_that_disagrees_with_the_deployment_fails_the_doctor`

### Requirement: Synchronous calls between units are declared

`tools/asdlc/repo_doctor.py` SHALL exit non-zero when `infra/compose/services.yaml` gives a unit an address setting
(`*_ADDR` or `*_URL`) of another unit and `units.yaml` does not declare that call, when an `UPSTREAM_*_ADDR` names no
unit, when `ai` code reads an `*_ADDR` setting that no declared `ai` call names, or when the default of an
`*_ADDR` or `*_URL` setting in `ai` code names a unit that `ai` has no declared call to. An `*_ADDR` whose only
defaults are a port without a host, such as `:9464`, is a bind address and SHALL be ignored. It SHALL print a warning, without failing, for a declared call whose setting is used neither by compose nor by the caller's code.

#### Scenario: An undeclared upstream in compose fails the doctor

- **WHEN** `chat` gains `UPSTREAM_PAYMENT_ADDR=payment:50056`, or the `search` indexer gains an address of `order`
- **THEN** `repo_doctor` exits non-zero and names the caller, the callee and the setting
- **VERIFIED BY**: `tools/asdlc/tests/test_repo_doctor.py` `test_undeclared_compose_upstream_fails_the_doctor`

#### Scenario: An upstream that names no unit fails the doctor

- **WHEN** `chat` gains `UPSTREAM_GHOST_ADDR=team-ghost-svc:50099`
- **THEN** `repo_doctor` exits non-zero and names `chat` and `UPSTREAM_GHOST_ADDR`
- **VERIFIED BY**: `tools/asdlc/tests/test_repo_doctor.py` `test_upstream_that_names_no_unit_fails_the_doctor`

#### Scenario: An undeclared ai upstream fails the doctor

- **WHEN** `ai` gains `ASSISTANT_ORDER_ADDR`, once in compose with an address of `order` and once as a Python setting, or a Python setting `ASSISTANT_ORDER_URL` with the default `http://order:50055`
- **THEN** `repo_doctor` exits non-zero in each case and names `ai` and the setting
- **VERIFIED BY**: `tools/asdlc/tests/test_repo_doctor.py` `test_undeclared_ai_compose_upstream_fails_the_doctor`, `test_undeclared_ai_code_upstream_fails_the_doctor`

#### Scenario: A ai bind address passes the doctor

- **WHEN** `ai` code gains the setting `METRICS_ADDR` with the default `:9464`
- **THEN** `repo_doctor` exits zero
- **VERIFIED BY**: `tools/asdlc/tests/test_repo_doctor.py` `test_ai_setting_that_calls_no_undeclared_unit_passes_the_doctor`

#### Scenario: A declared call nobody uses is reported

- **WHEN** `units.yaml` declares a call from `referral` to `audit` that neither compose nor `referral` code uses
- **THEN** `repo_doctor` prints a warning naming both units and the setting, and exits zero
- **VERIFIED BY**: `tools/asdlc/tests/test_repo_doctor.py` `test_declared_call_nobody_uses_is_reported`

### Requirement: Counts do not fall below the base

`tools/asdlc/units.py --check --base <commit>` SHALL exit non-zero when the number of units, manifests, features of a status, compose services, codegen files or routed files of a risk tag is smaller than at the merge-base. A commit trailer `Counts-Fall: <reason>` in the branch SHALL allow it.

#### Scenario: A count under the base fails the check

- **WHEN** a branch has fewer manifests, compose services, codegen files, automated features or routed files than its base
- **THEN** the check names the count, both numbers and the trailer
- **VERIFIED BY**: `tools/asdlc/tests/test_units.py` `test_a_count_under_the_base_fails`, `test_routed_files_are_counted`

#### Scenario: A fall with a reason passes

- **WHEN** a commit of the branch has the trailer `Counts-Fall`
- **THEN** the check passes
- **VERIFIED BY**: `tools/asdlc/tests/test_units.py` `test_a_fall_with_a_reason_passes`

#### Scenario: More than the base needs no change of a number

- **WHEN** a branch adds a service
- **THEN** the check passes
- **VERIFIED BY**: `tools/asdlc/tests/test_units.py` `test_more_than_the_base_passes_without_a_number_to_raise`

### Requirement: An app image takes the contract files that its code imports

`tools/asdlc/repo_doctor.py` SHALL exit non-zero when the code of an app, or of a shared web package that it uses, imports a folder of `contracts` that the Dockerfile of the app does not copy before the build or that its `Dockerfile.dockerignore` leaves out. A shared module that the app does not use SHALL NOT count.

#### Scenario: A contract folder that the image misses fails the doctor

- **WHEN** the app or a shared module that it uses imports a folder of `contracts`, and the Dockerfile or the allow-list does not name it
- **THEN** the doctor names the app and the folder
- **VERIFIED BY**: `tools/asdlc/tests/test_repo_doctor.py` `test_an_app_image_gets_the_contract_files_that_its_code_imports`
