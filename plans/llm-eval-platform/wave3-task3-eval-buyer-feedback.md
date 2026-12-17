# [W3-T3] eval-buyer-feedback

## Role
feature-run worker (change `openspec/changes/eval-buyer-feedback`)

## Objective
Implement OpenSpec change `eval-buyer-feedback` test-first per its tasks.md; context in plans/llm-eval-platform/00-spec.md, interfaces.md and the change's proposal.md.
- team-frontend: vendored `eval.proto` + `FeedbackService` client; `recordAssistantFeedback` gateway wrapper and `recordAssistantFeedbackAction` (no session -> reject, `stored=false` = success, errors swallowed, no id logging); thumbs on `AssistantChatView` with consent check at render and click, optimistic update with rollback, one in-flight vote per reply; `(shop)/assistant/page.tsx` passes `signedIn`.
- depends_on: eval-gateway-routes (merged)
- base: `feat/llm-eval-platform` after wave 2 merged

## Write-set (EXCLUSIVE)
- team-frontend/proto/platform/eval/**
- team-frontend/src/lib/gateway/client.ts
- team-frontend/src/lib/gateway/ai.ts
- team-frontend/src/lib/gateway/ai.test.ts
- team-frontend/src/lib/gateway/feedback.ts
- team-frontend/src/lib/gateway/feedback.test.ts
- team-frontend/src/features/assistant/**
- team-frontend/src/app/(shop)/assistant/**
- team-frontend/README.md
- team-frontend/FEATURES.yaml
- platform-e2e/tests/e2e/features/frontend/buyer_ai_surfaces.feature
- platform-e2e/tests/e2e/step_definitions/buyer_ai_surfaces_steps.py
- platform-e2e/tests/e2e/step_definitions/test_buyer_ai_surfaces.py
- platform-e2e/src/pages/assistant_page.py

## Verify
- `cd team-frontend && npm ci && npm run proto && npm run check && npm run build`
- `openspec validate eval-buyer-feedback --strict && python3 scripts/asdlc/spec_lint.py eval-buyer-feedback`
- e2e: `cd platform-e2e && HEADLESS=true $PY -m pytest tests/e2e/step_definitions/test_buyer_ai_surfaces.py -q` (PY=/Users/phuc.buidang/Documents/agora/platform-e2e/.venv/bin/python; feature env via `agora_env.py`; rebuild team-frontend :3000 first; services: team-frontend, team-gateway, team-identity, team-ai (mock mode), team-eval-migrate, team-eval-svc, postgres; the failed-vote scenario stops/restarts team-eval-svc)
