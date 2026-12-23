## REMOVED Requirements

### Requirement: The finetune pipeline is imported with history as finetune

**Reason**: it kept the six serving files and required a notice on them; the files are deleted.
**Migration**: none, nothing used them. "The finetune pipeline is imported with history and without its serving half" replaces it.

## ADDED Requirements

### Requirement: The finetune pipeline is imported with history and without its serving half

The workspace SHALL contain `contexts/ai/finetune/`, created with `git subtree add --prefix=platform-finetune` from the MLOps repo branch `main`, so that its commit history is kept and `artifacts/` is not tracked. The import SHALL NOT contain `ops/docker-compose.yml`. The unported serving half SHALL be absent: no serving, packaging, ONNX export or serving analysis module, no `config/serving.yaml`, no serving image, and no command for them; no compose service and no gitops manifest SHALL reference them. The imported tree and history SHALL contain no secrets.

#### Scenario: History is kept and the local stack is dropped
- **WHEN** `git rev-list --count` runs on the imported parent of the `git subtree add` commit
- **THEN** it counts more than one commit of the MLOps history, and `contexts/ai/finetune/ops/docker-compose.yml` does not exist
- **VERIFIED BY**: `e2e` `test_pft_import.py::test_history_kept_and_local_stack_dropped`

#### Scenario: The serving half is gone
- **WHEN** the tree of `contexts/ai/finetune` and the compose and gitops manifests are inspected
- **THEN** `serve/`, `package.py`, `optimize.py`, `serve_analyzer.py`, `config/serving.yaml` and `ops/serve-cpu/` do not exist, and no compose service or gitops manifest references any of them
- **VERIFIED BY**: `e2e` `test_pft_import.py::test_serving_half_is_gone`; `contexts/ai/finetune/tests/test_import_hygiene.py::test_removed_modules_are_gone`

#### Scenario: The serving commands are gone
- **WHEN** `optimize`, `package`, `serve`, `deploy` or `analyze` is passed to the finetune command line
- **THEN** it is refused as an unknown command with exit code 2
- **VERIFIED BY**: `contexts/ai/finetune/tests/test_import_hygiene.py::test_serving_commands_are_gone`

#### Scenario: Artifacts are not committed
- **WHEN** `git ls-files contexts/ai/finetune/artifacts` is run
- **THEN** it prints nothing
- **VERIFIED BY**: `e2e` `test_pft_import.py::test_artifacts_untracked`

#### Scenario: The imported history has no secrets
- **WHEN** detect-secrets scans `finetune` (tree and subtree history)
- **THEN** it reports zero findings
- **VERIFIED BY**: `e2e` `test_pft_import.py::test_detect_secrets_zero_findings`

## MODIFIED Requirements

### Requirement: The weekly CronJob trains unattended on the GPU pool

`infra/gitops/platform/finetune/` SHALL define a CronJob with `suspend: true`, because finetune is a learning project and no service reads its model. The CronJob SHALL keep schedule `0 4 * * 0`, `concurrencyPolicy: Forbid`, `backoffLimit: 1`, `restartPolicy: Never`, the ADR-0011 GPU `nodeSelector` and `toleration`, and a `nvidia.com/gpu: 1` limit. An ArgoCD Application SHALL sync it. Its NetworkPolicy SHALL have no ingress and egress only to DNS, `mlflow`, MinIO, and TCP 443 to `0.0.0.0/0` excluding cluster CIDRs (HF dataset and base model). No Service or Ingress SHALL exist for it.

#### Scenario: The manifest is weekly, non-overlapping and bounded
- **WHEN** the CronJob manifest is rendered
- **THEN** `schedule` is `0 4 * * 0`, `concurrencyPolicy` is `Forbid`, `backoffLimit` is 1, `restartPolicy` is `Never`, and `MLFLOW_TRACKING_URI` targets the in-cluster `mlflow` Service
- **VERIFIED BY**: `e2e` `test_pft_deploy.py::test_cronjob_weekly_forbid`

#### Scenario: The schedule is suspended
- **WHEN** the CronJob manifest is rendered
- **THEN** `suspend` is `true`, so no run and no GPU request starts on the schedule
- **VERIFIED BY**: `infra/gitops/tests/test_finetune_manifests.py::FinetuneManifests::test_cronjob_is_suspended`

#### Scenario: The job lands on a GPU node
- **WHEN** the CronJob pod template is rendered
- **THEN** it has the ADR-0011 GPU `nodeSelector` and `toleration`, and the container limit `nvidia.com/gpu` is `1`
- **VERIFIED BY**: `e2e` `test_pft_deploy.py::test_cronjob_gpu_pool`

#### Scenario: The pod is isolated and unreachable
- **WHEN** the NetworkPolicy and kustomization are rendered
- **THEN** the policy has no ingress rule, egress allows only DNS, `mlflow`, MinIO and TCP 443 to `0.0.0.0/0` with the cluster CIDRs in `except`, and no Service or Ingress exists for the job
- **VERIFIED BY**: `e2e` `test_pft_deploy.py::test_networkpolicy_egress_and_no_service`

#### Scenario: A rejected run completes and an outage run fails by exit code
- **WHEN** `main.py run` is executed in a subprocess with a rejected candidate, then with an unreachable registry
- **THEN** the exit codes are 0 and 1 respectively, and the champion alias is unchanged in both
- **VERIFIED BY**: `contexts/ai/finetune/tests/test_cli_exit_codes.py::test_rejected_exits_0_outage_exits_1`
