## MODIFIED Requirements

### Requirement: CI runs the library checks

`tools/asdlc/ci_local.sh` SHALL have a check of the unit `modelregistry` in its default job `python` that runs lint, type check and the offline pytest suite of `packages/python/modelregistry` on Python 3.10, and SHALL select it on changes under that path.

#### Scenario: Job triggers on library changes
- **WHEN** a change touches a file under `packages/python/modelregistry/**`
- **THEN** the `python` job of `ci_local.sh` selects the `modelregistry` check
- **VERIFIED BY**: `packages/python/modelregistry/tests/test_ci_gate.py::test_a_library_change_selects_the_library_check`

#### Scenario: A failing test fails the job
- **WHEN** one library test fails
- **THEN** the job is FAIL in the summary and `ci_local.sh` exits non-zero
- **VERIFIED BY**: `packages/python/modelregistry/tests/test_ci_gate.py::test_the_check_runs_lint_types_and_tests_and_swallows_no_failure`
