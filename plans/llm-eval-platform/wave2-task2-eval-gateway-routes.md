# [W2-T2] eval-gateway-routes

## Role
feature-run worker (change `openspec/changes/archive/2026-12-23-eval-gateway-routes`)

## Objective
Implement OpenSpec change `eval-gateway-routes` test-first per its tasks.md; context in plans/llm-eval-platform/00-spec.md, interfaces.md (Principals and scopes) and the change's proposal.md.
- team-gateway: required `UPSTREAM_EVAL_ADDR`; `Eval` upstream clients over one conn; `LabelingForwarder`, `EvalAdminForwarder`, `FeedbackForwarder` (callRead for report/list RPCs, callWrite otherwise, `RecordEvalRun` left unimplemented/unrouted); nine procedures in `adminProcedures` with `eval.label`/`eval.admin`/`ai:use`; principal metadata overwritten; no body or raw id logged; compose sets `UPSTREAM_EVAL_ADDR=team-eval:50067`.
- depends_on: eval-contract, eval-labeling-service (merged)
- base: `feat/llm-eval-platform` after wave 1 merged
- hot files: `docker-compose.services.yaml` (after eval-labeling-service; touch only the gateway env). Vendors `eval.proto` into `team-gateway/proto` (generated stubs are gitignored).
- also routes `AccountAdminService.CreateLabeler` (scope `admin`), human decision 2026-12-10 (spec-clarify during build).

## Write-set (EXCLUSIVE)
- team-gateway/proto/platform/eval/**
- team-gateway/internal/config/**
- team-gateway/internal/upstream/**
- team-gateway/internal/app/**
- team-gateway/internal/edge/eval*.go
- team-gateway/internal/edge/accountadmin*.go
- team-gateway/internal/edge/server.go
- team-gateway/internal/edge/unrouted_test.go
- team-gateway/internal/app/*_test.go
- team-gateway/proto/platform/identity/**
- team-gateway/internal/edge/policy*.go
- team-gateway/internal/edge/edge_logging_test.go
- team-gateway/.env.example
- team-gateway/README.md
- team-gateway/FEATURES.yaml
- docker-compose.services.yaml
- platform-e2e/tests/e2e/features/security/eval_gateway_routes.feature
- platform-e2e/tests/e2e/step_definitions/eval_gateway_routes_steps.py
- platform-e2e/tests/e2e/step_definitions/test_eval_gateway_routes.py
- platform-e2e/tests/e2e/support/eval_gateway_support.py
- platform-e2e/pyproject.toml (pytest markers only)

## Verify
- `cd team-gateway && buf generate --template buf.gen.local.yaml && make lint && go vet ./... && go test ./...`
- `docker compose -f docker-compose.services.yaml config -q`
- `openspec validate eval-gateway-routes --strict && python3 scripts/asdlc/spec_lint.py eval-gateway-routes && make -C platform-e2e features-check`
- e2e: `cd platform-e2e && HEADLESS=true $PY -m pytest tests/e2e/step_definitions/test_eval_gateway_routes.py -q` (PY=/Users/phuc.buidang/Documents/agora/platform-e2e/.venv/bin/python; feature env via `agora_env.py`; services: team-gateway, team-eval-migrate, team-eval-svc, team-identity, team-audit, postgres)
