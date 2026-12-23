## Why

The serving half of `contexts/ai/finetune` was imported from another project, is still written for a GLiNER model, and was
never ported: its commands fail, nothing imports it and nothing deploys it. It keeps `sagemaker`, the Triton clients and
`optimum` in the lock, and `sagemaker` carries the four HIGH findings of the dependency scan. The weekly CronJob asks for a
GPU every Sunday to train a model that no service reads.

## What Changes

- Delete `package.py`, `optimize.py`, `serve_analyzer.py`, `serve/`, `config/serving.yaml`, the CPU serving image
  (`ops/serve-cpu/`) and the two serving environment templates.
- Delete the commands `optimize`, `package`, `serve`, `deploy` and `analyze`, with their paths and config accessor.
- Drop the dependencies that only this code used: `sagemaker`, `tritonclient`, `triton-model-analyzer`, `optimum`,
  `fastapi`, `uvicorn` and `prometheus-client`. `onnx`, which `perf/` imports and `optimum` brought in, is named directly.
- Suspend the CronJob. The schedule and the GPU settings stay, so one field turns it on again.
- The README says that finetune is a learning project.
- No change to `perf/`, to the training pipeline, or to the registry pieces and the policy that modelregistry uses.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `finetune`: the serving half is absent instead of marked as not ported, and the CronJob is suspended.

## Impact

`contexts/ai/finetune`, `infra/gitops/platform/finetune`, the static e2e checks. Rollback is a code revert; Git keeps the
deleted files.

## Non-goals

Porting the serving code, removing finetune, or changing the publish gate.

## Non-functional requirements

- The dependency scan of `contexts/ai/finetune/uv.lock` reports no fixable HIGH or CRITICAL finding.
- No GPU is requested on a schedule.

## Data classification

No personal data: the pipeline trains on the public AG News dataset. No stored data changes.

## Threat model

The attack surface shrinks: an unauthenticated HTTP endpoint, a cloud deployment script and vulnerable packages are removed.
No permission, network rule or credential is added.
