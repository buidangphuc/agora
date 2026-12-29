## REMOVED Requirements

### Requirement: CI runs the offline tests without a GPU or dataset

**Reason**: the CI has no job for `finetune`, whose libraries take about 4 GB.

**Migration**: "The tests run offline".

## MODIFIED Requirements

### Requirement: The training image and compose job run the pipeline against agora infra

`contexts/ai/finetune/Dockerfile` SHALL build the training image, and `infra/compose/services.yaml` SHALL define service `finetune` under profile `jobs` with `MLFLOW_TRACKING_URI=http://mlflow:5050` and MinIO credentials from agora infra. The service SHALL NOT start without the `jobs` profile.

#### Scenario: The service is in the jobs profile only
- **WHEN** `docker compose config --services` is run without profiles, and then with `--profile jobs`
- **THEN** `finetune` is absent in the first output and present in the second, with `MLFLOW_TRACKING_URI` equal to `http://mlflow:5050`
- **VERIFIED BY**: `tools/asdlc/tests/test_finetune_job.py` `test_finetune_runs_only_in_the_jobs_profile`

#### Scenario: The image builds without a GPU
- **WHEN** `docker build contexts/ai/finetune` runs on a host with no GPU
- **THEN** the build exits 0 and the image entrypoint runs `python main.py run`
- **VERIFIED BY**: `contexts/ai/finetune/tests/test_import_history.py` `test_image_starts_the_pipeline`

## ADDED Requirements

### Requirement: The tests run offline

`make -C contexts/ai/finetune test` SHALL pass with no GPU, no dataset download and no running MLflow server (a local file store is used). No CI job runs it; it is run by hand after a change of the unit.

#### Scenario: The suite passes with the network blocked

- **WHEN** `pytest tests/` runs in `contexts/ai/finetune` with network access disabled and no `artifacts/` dataset
- **THEN** all tests pass
- **VERIFIED BY**: `contexts/ai/finetune/tests` full run via `make -C contexts/ai/finetune test`
