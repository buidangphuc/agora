# [W2-T1] eval-inline-guard

## Role
feature-run worker (change `openspec/changes/eval-inline-guard`)

## Objective
Implement OpenSpec change `eval-inline-guard` test-first per its tasks.md; context in plans/llm-eval-platform/00-spec.md, interfaces.md (Langfuse conventions, team-ai config and metrics) and the change's proposal.md.
- team-ai ShoppingAssistant: settings `ASSISTANT_GUARD_*`/`ASSISTANT_ARM_*`, rule classifier (feature tag), guard via `ModelRouter.chat_model("judge")` with hold (regenerate once, safe answer, `guard_fail`/`guard_error`) and flag (bounded background check) modes, Flipt arm assigner (HMAC sticky, overrides), `synthetic` tag iff principal is service `service-eval-synth`, Langfuse tracing of the unary call, pinned Prometheus metrics.
- depends_on: eval-binary-judges (merged)
- base: `feat/llm-eval-platform` after wave 1 merged
- hot files: team-ai assistant module `app/modules/business/ai_assistant/**` (next: eval-l1-synthetic, wave 4). Do not edit `docker-compose.services.yaml` (eval-gateway-routes owns it this wave): put e2e-only env in `platform-e2e/compose/assistant-guard.override.yaml`.

## Write-set (EXCLUSIVE)
- team-ai/app/modules/business/ai_assistant/**
- team-ai/app/core/config/**
- team-ai/app/transport/grpc/servicers/ai.py
- team-ai/app/bootstrap/addons/assistant.py
- team-ai/app/modules/ai/llm/langfuse.py
- team-ai/tests/unit/modules/ai_assistant/**
- team-ai/tests/unit/core/test_assistant_settings.py
- team-ai/tests/unit/transport/**
- team-ai/.env.example
- team-ai/README.md
- team-ai/FEATURES.yaml
- platform-e2e/tests/e2e/features/ai/assistant_guard.feature
- platform-e2e/tests/e2e/features/ai/assistant_arms.feature
- platform-e2e/tests/e2e/features/ai/assistant_synthetic_tag.feature
- platform-e2e/tests/e2e/features/ai/assistant_metrics.feature
- platform-e2e/tests/e2e/step_definitions/assistant_guard_steps.py
- platform-e2e/tests/e2e/step_definitions/assistant_arms_steps.py
- platform-e2e/tests/e2e/step_definitions/assistant_synthetic_tag_steps.py
- platform-e2e/tests/e2e/step_definitions/assistant_metrics_steps.py
- platform-e2e/tests/e2e/step_definitions/test_assistant_guard.py
- platform-e2e/tests/e2e/step_definitions/test_assistant_arms.py
- platform-e2e/tests/e2e/step_definitions/test_assistant_synthetic_tag.py
- platform-e2e/tests/e2e/step_definitions/test_assistant_metrics.py
- platform-e2e/tests/e2e/support/assistant_guard_support.py
- platform-e2e/tests/e2e/support/langfuse_support.py
- platform-e2e/fakes/llm_fake/**
- platform-e2e/compose/assistant-guard.override.yaml
- platform-e2e/pyproject.toml (pytest markers only)

## Verify
- `cd team-ai && uv sync --dev --all-extras && uv run --all-extras python -m scripts.gen_proto && uv run --all-extras pytest -q && uv run --all-extras python -m scripts.run_eval --min-score 0.8 && uv run --all-extras python -m scripts.check_env_example`
- `cd platform-e2e && $PY -m pytest fakes/llm_fake/tests -q`
- e2e: `cd platform-e2e && HEADLESS=true $PY -m pytest tests/e2e/step_definitions/test_assistant_guard.py tests/e2e/step_definitions/test_assistant_arms.py tests/e2e/step_definitions/test_assistant_synthetic_tag.py tests/e2e/step_definitions/test_assistant_metrics.py -q`, then re-run `test_llm_judge.py -m langfuse` (assistant-path scenarios of eval-binary-judges) (PY=/Users/phuc.buidang/Documents/agora/platform-e2e/.venv/bin/python; feature env via `agora_env.py`; services: team-ai, llm-fake, flipt, langfuse profile, team-gateway, team-identity, team-search/listing grounding path)

## Task 1.5 notes
- Wiring deferred: ArmAssigner is not constructed or passed to ShoppingAssistantService in bootstrap/services.py or addons/assistant.py; the settings it needs (RECS_FLIPT_URL, ASSISTANT_ARM_FLAG, ASSISTANT_ARM_TIMEOUT_MS, HMAC key) are outside the 1.5 write-set. Deferred to task 1.1 or 1.2b.
- Real-router plumbing deferred: the replier passes model_target and prompt_version as kwargs to llm.ainvoke; resolving them through a router/llm factory and prompt resolver belongs to the later wiring task.
