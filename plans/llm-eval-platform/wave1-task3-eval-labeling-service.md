# [W1-T3] eval-labeling-service

## Role
feature-run worker (change `openspec/changes/archive/2026-12-23-eval-labeling-service`)

## Objective
Implement OpenSpec change `eval-labeling-service` test-first per its tasks.md (EB/EL/EC/EJ/ER/EO ids); context in plans/llm-eval-platform/00-spec.md, interfaces.md (team-eval section) and the change's design.md.
- New Go service `team-eval` (gRPC :50067, Postgres `eval_db`, scaffolded from team-audit): Langfuse snapshot poller, batches/sampling, blind queue with controls, NextTask/SubmitLabel, reliability (gold, self-consistency, kappa), judge agreement and write-back, review items, buyer feedback with consent lookup as `service-team-eval`, consent sweep, Parquet behaviour labels, `RecordEvalRun` (`eval.run`), retention + `UserErased`; `eval_dash` views and `eval_ro` role.
- Compose `team-eval-migrate`/`team-eval-svc`, `eval_db` in platform-core postgres-init, Prometheus scrape, AGENTS.md port table (repo-doctor).
- depends_on: eval-contract (merged)
- base: `feat/llm-eval-platform` after wave 0 merged
- hot files: `docker-compose.services.yaml` (next: eval-gateway-routes, wave 2); `platform-core/infra/docker-compose.yaml` (next: eval-dashboards, wave 3). Until eval-gateway-routes merges, e2e calls team-eval gRPC directly with minted principals (task 2.9). Seed Langfuse from an `eval_*` support module, not `langfuse_support.py` (owned by eval-binary-judges this wave).

## Write-set (EXCLUSIVE)
- team-eval/**
- docker-compose.services.yaml
- platform-core/infra/postgres-init/**
- platform-core/infra/observability/prometheus/**
- platform-core/infra/docker-compose.yaml
- AGENTS.md
- CODEOWNERS
- platform-e2e/tests/e2e/features/eval/**
- platform-e2e/tests/e2e/step_definitions/eval_*
- platform-e2e/tests/e2e/step_definitions/test_eval_*
- platform-e2e/tests/e2e/support/eval_*
- platform-e2e/compose/eval-labeling*.override.yaml
- platform-e2e/pyproject.toml (pytest markers only)

## Verify
- `cd team-eval && buf generate && go vet ./... && go test ./...` (plus `make lint` with sloglint forbidden keys)
- `docker compose -f docker-compose.services.yaml config -q`
- `python3 scripts/repo_doctor.py`
- `openspec validate eval-labeling-service --strict`
- e2e: `cd platform-e2e && HEADLESS=true $PY -m pytest tests/e2e/step_definitions/test_eval_*.py -q` (PY=/Users/phuc.buidang/Documents/agora/platform-e2e/.venv/bin/python; feature env via `agora_env.py`; services: team-eval-migrate, team-eval-svc, postgres, redpanda, langfuse (profile `langfuse`), team-identity, team-audit; minio for the Parquet export fixture)
