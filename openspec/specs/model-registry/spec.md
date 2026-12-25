# model-registry Specification

## Purpose
Provides the MLflow server and the library that store model versions, for local use and in the cluster.

## Requirements

### Requirement: MLflow registry runs on the infra stack

The infra compose stack SHALL run an MLflow server of version 3.18.2 reachable at `http://mlflow:5050` inside the stack and on host port 5050. Its backend store SHALL be a dedicated `postgres-mlflow` container, not the shared `postgres`. Its artifact root SHALL be `s3://mlflow-artifacts` on the existing MinIO. The `minio-init` job SHALL create the bucket `mlflow-artifacts` idempotently.

#### Scenario: Server is up with the pinned version
- **WHEN** the infra stack is started and `GET http://localhost:5050/version` is called
- **THEN** the response status is 200 and the body is `3.18.2`
- **VERIFIED BY**: `packages/python/modelregistry/tests/test_infra_config.py` `test_mlflow_pinned_v3_18_2_on_5050`

#### Scenario: A run and a registered model version are stored with artifacts in MinIO
- **WHEN** a client logs one run with a model artifact and creates a version of registered model `e2e-registry-probe` against `http://localhost:5050`
- **THEN** the version exists in the registry and the artifact object exists in bucket `mlflow-artifacts`
- **VERIFIED BY**: `packages/python/modelregistry/tests/integration/test_real_server.py` `test_run_and_artifact_are_stored_in_minio`; `packages/python/modelregistry/tests/test_infra_config.py` `test_mlflow_artifacts_on_minio`

#### Scenario: Bucket creation is idempotent
- **WHEN** `minio-init` runs a second time on a stack where `mlflow-artifacts` already exists
- **THEN** the job exits with status 0 and the bucket and its objects are unchanged
- **VERIFIED BY**: `packages/python/modelregistry/tests/integration/test_real_server.py` `test_a_second_init_run_keeps_the_stored_objects`; `packages/python/modelregistry/tests/test_registry_bucket.py` `test_minio_init_only_creates_the_registry_bucket`; `packages/python/modelregistry/tests/test_infra_config.py` `test_minio_init_creates_registry_bucket_idempotently`

#### Scenario: Backend store is not the shared postgres
- **WHEN** the rendered infra compose config is inspected
- **THEN** the `mlflow` backend store URI points at host `postgres-mlflow` and no `mlflow` database exists in the shared `postgres` init script
- **VERIFIED BY**: `packages/python/modelregistry/tests/test_infra_config.py::test_backend_store_is_dedicated`

### Requirement: Registry is deployed cluster-internal through gitops

The gitops repo SHALL contain `platform/mlflow` manifests and an ArgoCD application `mlflow`. The manifests SHALL define a ClusterIP Service on port 5050, a `postgres-mlflow` backend, and SHALL define no Ingress. Database and S3 credentials SHALL come from Vault references, never as literals in a manifest.

#### Scenario: No ingress is rendered
- **WHEN** `kustomize build infra/gitops/platform/mlflow` is rendered
- **THEN** the output contains zero resources of kind `Ingress` and exactly one Service of type ClusterIP exposing port 5050
- **VERIFIED BY**: `infra/gitops/tests/test_mlflow_manifests.py::test_no_ingress_clusterip_only`

#### Scenario: Manifests without a literal secret
- **WHEN** the rendered manifests are scanned for `password`, `secret` and `access_key` values
- **THEN** every such value is a reference to a Secret or ExternalSecret and a literal credential string fails the test
- **VERIFIED BY**: `infra/gitops/tests/test_mlflow_manifests.py::test_credentials_from_vault_refs`

#### Scenario: ArgoCD application points at the manifests
- **WHEN** `infra/gitops/apps/mlflow.yaml` is parsed
- **THEN** its source path is `platform/mlflow` and it defines a destination namespace
- **VERIFIED BY**: `infra/gitops/tests/test_mlflow_manifests.py::test_argocd_app_source_path`

### Requirement: ADR-0017 records the decision

`docs/adr/0017-unified-model-registry-and-publish-gate.md` SHALL exist with Status, Context, Decision, Alternatives and Consequences, SHALL state that it supersedes ADR-0014 and the MLflow rejection in ADR-0013, and SHALL record the consumer rule that MLflow must not store person identifiers.

#### Scenario: Supersession is visible from the old ADRs
- **WHEN** ADR-0014 and ADR-0013 are read
- **THEN** each carries a status line naming ADR-0017 as superseding it (ADR-0013 for its MLflow alternative only)
- **VERIFIED BY**: `packages/python/modelregistry/tests/test_adr.py::test_supersession_lines`

#### Scenario: Consumer privacy rule is recorded
- **WHEN** ADR-0017 is read
- **THEN** it contains a statement that MLflow runs, tags and artifacts must not contain person identifiers, interaction rows or per-person lists
- **VERIFIED BY**: `tests/test_adr.py::test_privacy_rule_present`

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

### Requirement: ADR-0017 records the concurrency and state model

ADR-0017 SHALL state the version states (`pending`, `promotable`, `promoted`, `rejected`), that a crash between `evaluate` and `apply` leaves aliases unchanged, and that the library assumes a single writer per model, guaranteed by `concurrencyPolicy: Forbid` on the trainer CronJobs, without a lock.

#### Scenario: Single-writer assumption is written down
- **WHEN** ADR-0017 is read
- **THEN** it names `concurrencyPolicy: Forbid`, the four version states and the statement that no lock is taken
- **VERIFIED BY**: `tests/test_adr.py::test_single_writer_and_states_recorded`

#### Scenario: ADR without the state model fails the check
- **WHEN** the ADR text lacks `concurrencyPolicy: Forbid` or any of the four state names
- **THEN** the check fails and names the missing term
- **VERIFIED BY**: `tests/test_adr.py::test_adr_rejects_missing_sections`
