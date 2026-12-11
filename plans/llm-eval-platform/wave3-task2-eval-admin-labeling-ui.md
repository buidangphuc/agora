# [W3-T2] eval-admin-labeling-ui

## Role
feature-run worker (change `openspec/changes/eval-admin-labeling-ui`)

## Objective
Implement OpenSpec change `eval-admin-labeling-ui` test-first per its tasks.md; context in plans/llm-eval-platform/00-spec.md, interfaces.md and the change's proposal.md.
- team-frontend-admin: gateway client `src/lib/gateway/eval.ts`; `eval.label` scope helpers and labeler-only shell; `/label` blind labelling screen; labeler route guarding (`admin/layout.tsx`, `/api/admin/**`); `/admin/eval/batches`, `/admin/eval/labelers` (one-time password shown once, no browser storage); forced `/change-password` on `must_change_password`; assistant review items merged into `ModerationQueueView`.
- depends_on: eval-gateway-routes, eval-labeler-role (merged)
- base: `feat/llm-eval-platform` after wave 2 merged
- note: CreateLabeler is routed by eval-gateway-routes (W2); vendors `eval.proto` into `team-frontend-admin/proto`.

## Write-set (EXCLUSIVE)
- platform-e2e/schemas/features.schema.json (add persona/login value labeler only)
- team-frontend-admin/src/**
- team-frontend-admin/proto/platform/eval/**
- team-frontend-admin/buf.gen.yaml
- team-frontend-admin/README.md
- team-frontend-admin/FEATURES.yaml
- platform-e2e/tests/e2e/features/frontend/admin_eval_labeling_ui.feature
- platform-e2e/tests/e2e/step_definitions/admin_eval_labeling_ui_steps.py
- platform-e2e/tests/e2e/step_definitions/test_admin_eval_labeling_ui.py
- platform-e2e/tests/e2e/support/admin_eval_ui_support.py
- platform-e2e/src/pages/admin_label_page.py
- platform-e2e/src/pages/admin_eval_*.py
- platform-e2e/src/pages/admin_moderation_page.py
- platform-e2e/src/pages/change_password_page.py
- platform-e2e/pyproject.toml (pytest markers only)

## Verify
- `cd team-frontend-admin && npm ci && npm run proto && npm run check && npm run build`
- `cd fe-platform && npm run vendor:check`
- `openspec validate eval-admin-labeling-ui --strict`
- e2e: `cd platform-e2e && HEADLESS=true $PY -m pytest tests/e2e/step_definitions/test_admin_eval_labeling_ui.py -q` (PY=/Users/phuc.buidang/Documents/agora/platform-e2e/.venv/bin/python; feature env via `agora_env.py`; rebuild team-frontend-admin :3002 first; services: team-frontend-admin, team-gateway, team-identity, team-audit, team-eval-migrate, team-eval-svc, team-domain (listing moderation queue), postgres)
