## MODIFIED Requirements

### Requirement: The training image and compose job run the pipeline against agora infra

`platform-finetune/Dockerfile` SHALL build the training image, and `docker-compose.services.yaml` SHALL define service `platform-finetune` under profile `jobs` with `MLFLOW_TRACKING_URI=http://mlflow:5050` and MinIO credentials from agora infra. The service SHALL NOT start without the `jobs` profile.

#### Scenario: The service is in the jobs profile only
- **WHEN** `docker compose config --services` is run without profiles, and then with `--profile jobs`
- **THEN** `platform-finetune` is absent in the first output and present in the second, with `MLFLOW_TRACKING_URI` equal to `http://mlflow:5050`
- **VERIFIED BY**: `platform-e2e` `test_pft_deploy.py::test_compose_service_in_jobs_profile`

#### Scenario: The image builds without a GPU
- **WHEN** `docker build platform-finetune` runs on a host with no GPU
- **THEN** the build exits 0 and the image entrypoint runs `python main.py run`
- **VERIFIED BY**: `platform-e2e` `test_pft_deploy.py::test_image_builds_cpu_host`
