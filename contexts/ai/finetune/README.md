# MLOps: Fine-Tuning Pipeline + GPU Performance Platform

**This is a learning project.** No service reads its model, nothing here is served, and its weekly CronJob is suspended
(`suspend: true` in `infra/gitops/platform/finetune/cronjob.yaml`). Run it by hand.

Two products in one repo: a fine-tuning **pipeline** (ingest → validate → train → evaluate → gate → version)
and a **GPU perf platform** (`datascience perf …`) that tunes training throughput, inference and kernels, and
profiles any workload. **Every tuned result is bound to the GPU it was measured on**: training and inference GPUs
are declared separately in `config/hardware.yaml`, and a config tuned on GPU A is refused on GPU B.

## Scope

The pipeline fine-tunes a causal LM (Qwen2.5-0.5B-Instruct, AG News posed as generation), validates it
(calibration, confidence intervals, error analysis), gates it on a metric and versions it with lineage.
Fine-tune methods: `full`, `lora`, `qlora`, `qat`. It is generic via config, not tied to one model or dataset.
Philosophy (fastai-style): a minimal core that runs with sane defaults; every advanced capability is opt-in.

## Layout

```text
src/datascience/   pipeline components, tuning, registry, perf platform
config/            params, experiments, hardware, perf (one file per concern)
tests/             offline tests (no GPU, no downloads)
docs/              usage.md, agents/ (rules and code map)
ops/               job settings for a run on the host
```

## Quickstart

```bash
uv sync --frozen --extra dev --extra cpu && . .venv/bin/activate
python main.py run                      # full pipeline (downloads a sample dataset on first run)
python main.py infer --text "Central bank raises interest rates"
make test                               # offline, no GPU
```

## Status

Built: fine-tune methods, shared MLflow registry gate (champion/previous, rollback via `python -m modelregistry`), GPU perf platform with PTQ
schemes. GPU smoke passed on a V100 on 2026-10-12; int4-wo, fp8 and bf16 are unverified (need sm_80+).
**Not built:** serving (the unported serving code was deleted; Git history keeps it), production monitoring, CI/CD.

## Registry

Models are published to the shared registry (modelregistry on MLflow, model `finetune-classifier`;
policy in `packages/python/modelregistry/src/modelregistry/policies.yaml`). Set
`MLFLOW_TRACKING_URI`. Promote or roll back with `python -m modelregistry promote|rollback finetune-classifier`.

## Docs

- [docs/usage.md](docs/usage.md): pipeline, commands, install profiles, config files, GPU smoke runbook
- [docs/agents/project.md](docs/agents/project.md): checks, tracker, rules for contributors
- [../../../openspec/specs/](../../../openspec/specs/): specs `finetune`, `llm-finetune`, `qat`, `quant-report`, `quant-schemes` (repo root)
