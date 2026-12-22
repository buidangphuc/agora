## Why

The trivy gate fails on `mlflow-skinny` 3.14.0 (CVE-2026-150441, HIGH): an authenticated user of an MLflow server
can overwrite the `mlflow.artifactLocation` trace tag and read another experiment's trace artifacts. Versions from
3.7.0 up to 3.18.0 are affected and no 3.14 patch exists. The flaw is in the server, so the server moves with the
clients.

## What Changes

- The infra compose `mlflow` service uses the official `ghcr.io/mlflow/mlflow:v3.18.2-full` (ships psycopg2 and
  boto3). `burakince/mlflow` has no 3.18 tag. The official image defaults to root, so the service runs as
  `1001:1001`.
- platform-gitops `platform/mlflow` sets `runAsNonRoot` with uid 1001; `deploy/images/services.map` retags the new
  image as `platform-mlflow`.
- Clients move with the server: `py-modelregistry` `mlflow-skinny>=3.18.2,<3.19`, platform-e2e
  `mlflow-skinny==3.18.*`, platform-finetune and its CI/Dockerfile `mlflow>=3.18.2,<3.19`.
- ADR-0017 records the new server version.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `model-registry`: "MLflow registry runs on the infra stack" pins version 3.18.2 instead of 3.14.0.

## Impact

- `platform-core/infra/docker-compose.yaml`, `platform-core/README.md`, ADR-0017,
  `platform-core/packages/py-modelregistry/{pyproject.toml,README.md,tests/test_infra_config.py}`,
  `platform-gitops/platform/mlflow/mlflow.yaml`, `deploy/images/services.map`,
  `platform-e2e/{pyproject.toml,uv.lock,tests/e2e/features/model_registry/model_registry.feature}`,
  `platform-recsys/uv.lock`, `platform-finetune/{pyproject.toml,Dockerfile}`, `.github/workflows/services-ci.yml`,
  `docs/agents/project.md`.
- Data: `mlflow db upgrade` migrates the `pg_mlflow_data` schema on first start. There is no downgrade: take a
  `pg_dump` of `postgres-mlflow` before the first start on an existing volume, with every trainer stopped.

## Non-goals

Upgrading localinfra or any other MLflow server; moving to 3.19, which needs Python 3.11 while the clients still
support 3.10; adding authentication to the registry.

## Non-functional requirements

- `GET /version` returns `3.18.2`; existing runs, registered models, aliases and artifacts stay readable after the
  upgrade.
- Server start adds only the `mlflow db upgrade` step (a no-op on an up-to-date schema).

## Data classification

No new data is collected, stored, logged or sent. Existing registry metadata is migrated in place.

## Threat model

- Assets: model registry metadata (postgres-mlflow) and model artifacts (MinIO `mlflow-artifacts`).
- Abuse cases: (1) cross-experiment artifact read through a trace tag -> fixed upstream in 3.18.0; (2) a container
  escape from a root process -> the server runs as uid 1001; (3) image replacement -> pinned official tag.
- Authz rule: unchanged; the registry has no ingress and is reached in-cluster or on 127.0.0.1 only.
