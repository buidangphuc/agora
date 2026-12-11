# [W1-T1] eval-binary-judges

## Role
feature-run worker (change `openspec/changes/eval-binary-judges`)

## Objective
Implement OpenSpec change `eval-binary-judges` test-first per its tasks.md; context in plans/llm-eval-platform/00-spec.md, interfaces.md (Langfuse conventions) and the change's design.md.
- Langfuse judges `relevance`, `groundedness`, `safety_scope`, `language_tone` become CATEGORICAL `pass|fail` with a critique (BOOLEAN fallback, design D1/D3), migrated in place (PATCH, never delete), rule filter tags `["chat", "assistant"]` + `isRootObservation`; `experiment.py` reports `pass_rates`; llm-fake gains the `judge_verdict` directive and enum/boolean structured replies.
- depends_on: none (independent of eval-contract)
- base: `feat/llm-eval-platform` after wave 0 merged
- caveat: e2e task 2.2 (`assistant_trace_judged`, `untagged_trace_not_judged`, `judge_failure_isolated` on the assistant path) needs eval-inline-guard tracing, which lands in wave 2; those scenarios stay red/pending here and go green at the wave-2 converge.

## Write-set (EXCLUSIVE)
- openspec/changes/eval-binary-judges/design.md (task 1.1 records the verified Langfuse shapes only)
- platform-langfuse/evaluators/**
- platform-langfuse/langfuse_setup/**
- platform-langfuse/tests/**
- platform-langfuse/README.md
- platform-langfuse/FEATURES.yaml
- platform-e2e/fakes/llm_fake/**
- platform-e2e/tests/e2e/features/ai/llm_judge.feature
- platform-e2e/tests/e2e/step_definitions/llm_judge_steps.py
- platform-e2e/tests/e2e/step_definitions/test_llm_judge.py
- platform-e2e/tests/e2e/support/langfuse_support.py
- platform-e2e/compose/langfuse-local.override.yaml

## Verify
- `cd platform-langfuse && uv run pytest -q`
- `cd platform-e2e && $PY -m pytest fakes/llm_fake/tests -q`
- e2e: `cd platform-e2e && HEADLESS=true $PY -m pytest tests/e2e/step_definitions/test_llm_judge.py -m langfuse -q` (PY=/Users/phuc.buidang/Documents/agora/platform-e2e/.venv/bin/python; run in a feature env via `agora_env.py` with the `langfuse` profile: langfuse + its postgres/clickhouse/minio, platform-langfuse bootstrap, llm-fake, team-ai, team-gateway, team-identity; assistant-path scenarios need eval-inline-guard)
