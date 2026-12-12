# [W4-T1] eval-l1-synthetic

## Role
feature-run worker (change `openspec/changes/eval-l1-synthetic`)

## Objective
Implement OpenSpec change `eval-l1-synthetic` test-first per its tasks.md (L1-*, GEN-*, EXP-* ids); context in plans/llm-eval-platform/00-spec.md, interfaces.md (L1 run history, synthetic traffic) and the change's design.md.
- team-ai: generic L1 assertions (`no_raw_ids`, `no_ungrounded_facts`, `language`), `evals/assistant_l1.jsonl` (5 features x 4 scenarios) + thresholds, `run_eval.py` per-cell counters with exact thresholds and exit codes 0/1/2, run-history client (`RecordEvalRun` as `service-team-ai`, warn-and-continue, `TEAM_EVAL_ADDR`), `scripts/generate_cases.py`; platform-langfuse `assistant-*` experiment calling `ShoppingAssistant` as `service-eval-synth` with `scenario:`/`gold_verdict` patches and `pass_rates`; llm-fake varied-list directive.
- depends_on: eval-inline-guard, eval-labeling-service (merged)
- base: `feat/llm-eval-platform` after wave 3 merged
- hot files: team-ai assistant module (after eval-inline-guard); vendors `eval.proto` into `team-ai/proto` (stubs under `app/transport/grpc/_pb` are gitignored).

## Write-set (EXCLUSIVE)
- team-ai/app/modules/ai/evals/**
- team-ai/app/modules/business/ai_assistant/**
- team-ai/evals/**
- team-ai/scripts/run_eval.py
- team-ai/scripts/run_history.py
- team-ai/scripts/generate_cases.py
- team-ai/proto/platform/eval/**
- team-ai/tests/unit/test_l1_assertions.py
- team-ai/tests/unit/test_run_eval_l1.py
- team-ai/tests/unit/test_run_history.py
- team-ai/tests/unit/test_generate_cases.py
- team-ai/tests/unit/test_assistant_l1_dataset.py
- team-ai/tests/unit/test_experiment_assistant.py
- team-ai/Makefile
- team-ai/.env.example
- team-ai/FEATURES.yaml
- platform-langfuse/langfuse_setup/**
- platform-langfuse/datasets/**
- platform-langfuse/tests/**
- platform-langfuse/README.md
- platform-e2e/fakes/llm_fake/**
- platform-e2e/tests/e2e/features/ai/eval_l1.feature
- platform-e2e/tests/e2e/features/ai/eval_synthetic.feature
- platform-e2e/tests/e2e/step_definitions/eval_l1_steps.py
- platform-e2e/tests/e2e/step_definitions/eval_synthetic_steps.py
- platform-e2e/tests/e2e/step_definitions/test_eval_l1.py
- platform-e2e/tests/e2e/step_definitions/test_eval_synthetic.py
- platform-e2e/tests/e2e/support/eval_service_principals.py
- platform-e2e/pyproject.toml (pytest markers only)

## Verify
- `cd team-ai && uv sync --dev --all-extras && uv run --all-extras python -m scripts.gen_proto && uv run --all-extras pytest -q && uv run --all-extras python -m scripts.run_eval --min-score 0.8 && make eval && uv run --all-extras python -m scripts.check_env_example`
- `cd platform-langfuse && uv run pytest -q`
- `cd platform-e2e && $PY -m pytest fakes/llm_fake/tests -q`
- e2e: `cd platform-e2e && HEADLESS=true $PY -m pytest tests/e2e/step_definitions/test_eval_l1.py tests/e2e/step_definitions/test_eval_synthetic.py -q` (PY=/Users/phuc.buidang/Documents/agora/platform-e2e/.venv/bin/python; feature env via `agora_env.py` with the `langfuse` profile; services: team-ai, llm-fake, langfuse, platform-langfuse bootstrap, team-eval-migrate, team-eval-svc, team-gateway, team-identity, postgres)
