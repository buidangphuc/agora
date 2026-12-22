## 1. Tests first

- [x] 1.1 `test_infra_config.py` pins `v3.18.2-full` and a non-root user; `model_registry.feature` expects version `3.18.2`

## 2. Change

- [x] 2.1 Compose `mlflow` on `ghcr.io/mlflow/mlflow:v3.18.2-full` as `1001:1001`
- [x] 2.2 platform-gitops `platform/mlflow` and `deploy/images/services.map`
- [x] 2.3 Clients: py-modelregistry, platform-e2e, platform-finetune (pyproject, Dockerfile, CI), lock files

## 3. Verification

- [x] 3.1 A 3.14.0 database upgraded by `mlflow db upgrade` serves its runs, versions, aliases and tags on 3.18.2; `GET /version` = `3.18.2`
- [x] 3.2 `model_registry` e2e against the 3.18.2 server
- [x] 3.3 `openspec validate mlflow-3-18 --strict`, py-modelregistry, platform-recsys and platform-finetune tests, trivy and gitleaks clean; Spark tests (Java 17) and the finetune image build not run locally
