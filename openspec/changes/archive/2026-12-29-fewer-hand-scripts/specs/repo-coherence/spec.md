## REMOVED Requirements

### Requirement: Counts stay at or above a committed floor

**Reason**: somebody had to raise the numbers by hand after each addition.

**Migration**: "Counts do not fall below the base".

### Requirement: The local gate compares with a base that exists

**Reason**: `ci_local.sh` is deleted.

**Migration**: "The checks of the whole repository run in the CI" of `ci-per-part`.

## ADDED Requirements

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
