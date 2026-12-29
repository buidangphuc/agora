## MODIFIED Requirements

### Requirement: CI runs the library checks

`packages/python/modelregistry/ci.yaml` SHALL run lint, type check and the offline pytest suite of `packages/python/modelregistry` on Python 3.10, and a change under that path SHALL start it.

#### Scenario: Job triggers on library changes
- **WHEN** a change touches a file under `packages/python/modelregistry/**`
- **THEN** the job `python` of the CI runs its checks
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_a_change_starts_only_the_checks_of_its_part`

#### Scenario: A failing test fails the job
- **WHEN** one library test fails
- **THEN** the job is red and names the library
- **VERIFIED BY**: `tools/asdlc/tests/test_ci_parts.py` `test_a_red_part_does_not_hide_the_others`
