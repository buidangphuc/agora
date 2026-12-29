## ADDED Requirements

### Requirement: The checks of the whole repository run in the CI

The job `repo` SHALL run on every branch, and on `main` unless the merged tree was green on its branch. It SHALL check the unit map and its counts, drift, `ci.yaml` and the borders of the contexts, the proof lines, new migrations, the risk routing, the feature manifests, mocks of our own services, the dashboards and the changed specs. Every check SHALL run, and the job SHALL name the red ones. The job SHALL compare with the merge-base, and SHALL fail when the base is not known.

#### Scenario: Every check of the repository runs

- **WHEN** one of the checks fails
- **THEN** the others still run, and the job fails and names it
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_every_check_of_the_repository_runs_and_the_red_ones_are_named`, `test_the_checks_of_the_repository_exist`

#### Scenario: A green tree is not checked again

- **WHEN** a merge has the tree that was green on its branch
- **THEN** the job is not planned; for every other commit it is
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_the_checks_of_the_repository_run_unless_the_tree_was_green`

#### Scenario: An unknown base is an error

- **WHEN** the base names no commit
- **THEN** the job fails before any check
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_an_unknown_base_is_an_error`

### Requirement: The tools are tested when they changed

The job `tools` SHALL run the tests of `tools`, of the e2e scripts and of `infra/gitops` when a file of `tools`, `infra`, `e2e`, `.gitea` or `.claude`, a map or config file of the root, a Dockerfile or a `ci.yaml` changed. Tests that need a container, a browser or a download of a scanner SHALL be named in `tools/ci/parts.py`, or live outside these folders.

#### Scenario: A change of the tools starts their tests

- **WHEN** a tool, a manifest, a Dockerfile or a `ci.yaml` changes, and in another branch only code and documents
- **THEN** the job is planned in the first case and is missing in the second
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_the_tools_are_tested_when_they_changed`

### Requirement: New Go code is linted

The checks of a Go part SHALL run `golangci-lint` with `packages/go/.golangci.yml` on the lines that are new since the base. Older findings SHALL NOT make a branch red.

#### Scenario: Only new lines are linted

- **WHEN** the default checks of a Go part are read
- **THEN** they run the linter with the shared configuration, and a line without a change since the base does not fail
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_new_go_code_is_linted`
