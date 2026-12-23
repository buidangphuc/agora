# [W1-T2] eval-labeler-role

## Role
feature-run worker (change `openspec/changes/archive/2026-12-23-eval-labeler-role`)

## Objective
Implement OpenSpec change `eval-labeler-role` test-first per its tasks.md; context in plans/llm-eval-platform/00-spec.md, interfaces.md (Principals and scopes, round-2 additions) and the change's proposal.md.
- team-identity: role `labeler` (scope `eval.label`), `eval.label`/`eval.admin` on admin, service-only `consent.read` (`service-team-eval`) and `eval.run` (`service-team-ai`); `AccountAdminService.CreateLabeler` (audit-first `labeler.create`, one-time password shown once, no consent rows, no `UserRegistered`); forced first-login password change (`must_change_password`, empty-scope token, `ChangePassword` only, Refresh re-reads the flag); `ConsentLookupService.GetUserConsent`.
- depends_on: eval-contract (merged)
- base: `feat/llm-eval-platform` after wave 0 merged
- note: the gateway route for `CreateLabeler` lands in eval-gateway-routes (W2); here test team-identity directly over internal gRPC; the gateway-client scenario goes green at the W2 converge.

## Write-set (EXCLUSIVE)
- team-identity/internal/**
- team-identity/cmd/**
- team-identity/tests/**
- team-identity/.env.example
- team-identity/README.md
- team-identity/FEATURES.yaml
- platform-e2e/tests/e2e/features/identity/labeler_role.feature
- platform-e2e/tests/e2e/step_definitions/labeler_role_steps.py
- platform-e2e/tests/e2e/step_definitions/test_labeler_role.py
- platform-e2e/tests/e2e/support/labeler_role_support.py
- platform-e2e/pyproject.toml (pytest markers only)

## Verify
- `cd team-identity && buf generate --template buf.gen.local.yaml && go vet ./... && go test ./...`
- `openspec validate eval-labeler-role --strict`
- e2e: `cd platform-e2e && HEADLESS=true $PY -m pytest tests/e2e/step_definitions/test_labeler_role.py -q` (PY=/Users/phuc.buidang/Documents/agora/platform-e2e/.venv/bin/python; feature env via `agora_env.py`; services: team-identity, team-audit, team-gateway, postgres, redpanda)
