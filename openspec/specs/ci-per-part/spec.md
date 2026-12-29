# ci-per-part Specification

## Purpose
What the CI checks before a push reaches GitHub: the parts that a branch changed, the whole repository and its tools, in clean containers without a store.

## Requirements

### Requirement: A change starts the checks of its part

Each context, `edge/gateway`, each app, `contracts` and the shared packages SHALL say in `ci.yaml` under `checks` what it runs, by kind (`go`, `python`, `web`). `tools/ci/parts.py plan` SHALL choose a part only when a file of it changed. Documents and files of no part SHALL start nothing. Every unit with code SHALL belong to a part, except `contexts/ai/finetune`. A red part SHALL NOT stop the other parts of its job, and SHALL make the job fail.

#### Scenario: Only the changed part is checked

- **WHEN** files of one part, of two parts, of documents or of `tools`, `infra` and `e2e` change
- **THEN** exactly the parts that hold changed code are chosen, and documents and files of no part start nothing
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_a_change_starts_only_the_checks_of_its_part`

#### Scenario: Every unit with code has checks

- **WHEN** `units.yaml` and the `ci.yaml` files are read
- **THEN** only `contexts/ai/finetune` is without checks
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_every_part_with_code_has_checks`

#### Scenario: A red part does not hide the others

- **WHEN** the check of the first of two parts fails
- **THEN** the second one still runs, and the job fails and names the first
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_a_red_part_does_not_hide_the_others`

### Requirement: Shared code compiles the other parts

A change of `packages/go`, `contracts`, `go.mod` or `go.sum` SHALL ask the `go` job to compile all Go code, test files included. A change of `packages/web`, `contracts`, `package.json` or `package-lock.json` SHALL ask the `web` job to type check every app. The tests of parts without a change SHALL NOT run, so a changed behaviour without a type error is not found here.

#### Scenario: A shared change asks for the compile

- **WHEN** a shared package, a contract or a root lock file changes
- **THEN** the plan holds its own part and the compile of the kinds that use it, and the tests of other parts are not planned
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_a_change_starts_only_the_checks_of_its_part`

### Requirement: The checks start no store

A job of the checks SHALL start no Postgres and no Kafka container. A test that needs a store SHALL be skipped in a job, and SHALL fail instead when `GO_SDK_REQUIRE_DOCKER` is set.

#### Scenario: A test that needs a store is skipped without Docker

- **WHEN** a store cannot start and `GO_SDK_REQUIRE_DOCKER` is not set
- **THEN** the test is skipped and does not fail
- **VERIFIED BY**: `packages/go/pkg/testkit/shared_internal_test.go` `TestSharedPostgresSkipsLaterCallersWithoutRequirement`

#### Scenario: A job cannot start a container

- **WHEN** the clean runner is installed
- **THEN** its jobs have no Docker socket
- **VERIFIED BY**: `tools/asdlc/tests/test_gitea.py` `test_jobs_of_the_clean_runner_get_a_container_without_the_docker_socket`

### Requirement: Each checked part is searched for secrets

For each part that a job checks, the job SHALL run gitleaks on the commits of the branch that touch the folder of the part, and a finding SHALL make the part red. Files outside the checked parts are not searched.

#### Scenario: The search runs for a part even when another one failed

- **WHEN** two parts are checked and the first one fails
- **THEN** gitleaks runs for the folder of the part, and the job fails
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_a_red_part_does_not_hide_the_others`

### Requirement: Every image has one fixed version

`tools/ci/images.py check` SHALL refuse a third-party image without a digest, one program in two versions that no rule allows, one tag with two digests and one program under two names. The first job of the workflow SHALL run it.

#### Scenario: An image without a digest is refused

- **WHEN** a Dockerfile, a compose file, a test or a script names an image without a digest
- **THEN** the check names it
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_images_pinned.py` `test_an_image_without_a_digest_is_reported`

#### Scenario: Two versions are refused

- **WHEN** two files name two versions of one program
- **THEN** the check names both
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_images_pinned.py` `test_two_versions_of_a_program_are_reported`

#### Scenario: One tag with two digests is refused

- **WHEN** one tag has two digests
- **THEN** the check names it
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_images_pinned.py` `test_one_tag_with_two_digests_is_reported`

#### Scenario: Two names of one program are refused

- **WHEN** one program is named in two ways
- **THEN** the check names both
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_images_pinned.py` `test_two_names_of_a_program_are_reported`

#### Scenario: An allowed variant passes

- **WHEN** two files name two variants that a rule allows
- **THEN** nothing is reported
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_images_pinned.py` `test_an_allowed_variant_is_not_reported`

#### Scenario: What names no third-party image passes

- **WHEN** a file holds a module name, an address, an own image or a document
- **THEN** nothing is reported
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_images_pinned.py` `test_what_names_no_third_party_image_is_left_alone`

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
