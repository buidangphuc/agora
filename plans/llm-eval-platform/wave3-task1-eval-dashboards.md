# [W3-T1] eval-dashboards

## Role
feature-run worker (change `openspec/changes/eval-dashboards`)

## Objective
Implement OpenSpec change `eval-dashboards` test-first per its tasks.md; context in plans/llm-eval-platform/00-spec.md, interfaces.md (team-eval read contract, team-ai metrics) and the change's design.md.
- Grafana: `EvalDB` datasource (uid `eval-db`, `eval_ro`, `$__env{GRAFANA_EVAL_DB_PASSWORD}`, limits), Prometheus uid pinned, "LLM eval" folder provider (`allowUiUpdates: false`) with dashboards l1-pass-rate, judge-pass-rate, judge-human-alignment, labeler-reliability, inline-guard, ab-arms over `eval_dash` views only; `check_dashboards.py` gate wired into the platform-core local gate; grafana env (anonymous off, sign-up off).
- depends_on: eval-labeling-service, eval-inline-guard (merged)
- base: `feat/llm-eval-platform` after wave 2 merged
- hot files: `platform-core/infra/docker-compose.yaml` (after eval-labeling-service; touch only the `grafana` environment).

## Write-set (EXCLUSIVE)
- platform-core/infra/observability/grafana/**
- platform-core/infra/observability/check_dashboards.py
- platform-core/infra/observability/tests/**
- platform-core/infra/docker-compose.yaml
- platform-core/Makefile
- platform-core/README.md
- platform-core/FEATURES.yaml
- platform-e2e/tests/e2e/features/ops/eval_dashboards.feature
- platform-e2e/tests/e2e/step_definitions/eval_dashboards_steps.py
- platform-e2e/tests/e2e/step_definitions/test_eval_dashboards.py
- platform-e2e/tests/e2e/support/eval_dashboards_support.py
- platform-e2e/src/pages/grafana_page.py
- platform-e2e/compose/eval-dashboards.override.yaml
- platform-e2e/pyproject.toml (pytest markers only)

## Verify
- `cd platform-core/infra/observability && python3 -m pytest tests -q && python3 check_dashboards.py`
- `docker compose -f platform-core/infra/docker-compose.yaml config -q`
- `openspec validate eval-dashboards --strict`
- e2e: `cd platform-e2e && HEADLESS=true $PY -m pytest tests/e2e/step_definitions/test_eval_dashboards.py -q` (PY=/Users/phuc.buidang/Documents/agora/platform-e2e/.venv/bin/python; feature env via `agora_env.py`; services: grafana, prometheus, postgres with `eval_db` (team-eval-migrate), team-eval-svc, team-ai for /metrics)
