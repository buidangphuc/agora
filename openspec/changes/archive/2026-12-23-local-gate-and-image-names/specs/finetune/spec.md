## MODIFIED Requirements

### Requirement: CI runs the offline tests without a GPU or dataset

`tools/asdlc/ci_local.sh` SHALL have a check of the unit `finetune` in its default job `python` that installs the CPU dev extras from `uv.lock` and runs `pytest tests` in `contexts/ai/finetune`. The tests SHALL pass with no GPU, no dataset download and no running MLflow server (a local file store is used).

#### Scenario: The CI job exists and is bounded
- **WHEN** the `finetune` check of `ci_local.sh` is read
- **THEN** it installs the locked `dev` and `cpu` extras on Python 3.11, runs `pytest` on `tests`, and does nothing else
- **VERIFIED BY**: `e2e/tests/e2e/static/test_pft_deploy.py::test_ci_job_offline`

#### Scenario: The suite passes with the network blocked
- **WHEN** `pytest tests/` runs in `contexts/ai/finetune` with network access disabled and no `artifacts/` dataset
- **THEN** all tests pass
- **VERIFIED BY**: `contexts/ai/finetune/tests` full run via `make -C contexts/ai/finetune test`

#### Scenario: A missing dependency fails the job
- **WHEN** a test imports a module that the CPU dev extras do not install
- **THEN** the job fails with a non-zero status instead of skipping the test
- **VERIFIED BY**: `e2e/tests/e2e/static/test_pft_deploy.py::test_ci_job_offline`
