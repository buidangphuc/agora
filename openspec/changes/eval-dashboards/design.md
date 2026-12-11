## Context

`platform-core/infra/docker-compose.yaml` runs Grafana 11.0.0 and Prometheus 2.55.1 and mounts
`observability/grafana/provisioning` read-only; only `datasources/datasources.yml` (Prometheus, Jaeger) exists.
`eval_db` lives on the shared `postgres` (host `postgres:5432`) once `eval-labeling-service` lands. Names below are
pinned in `plans/llm-eval-platform/interfaces.md`.

## Decisions

- Dashboards are JSON files under `provisioning/dashboards/llm-eval/`, loaded by a file provider into folder
  "LLM eval" with `allowUiUpdates: false`, so the repository is the only source. Datasource references use fixed
  uids (`prometheus`, `eval-db`), so a dashboard never depends on a generated id.
- The Postgres datasource reads schema `eval_dash` views, not tables. The views are the contract between
  team-eval and Grafana: the service can change tables without breaking dashboards, and the `eval_ro` role cannot
  see text or internal ids. Why: one place enforces the privacy rule.
- Guard numbers that are runtime counters come from Prometheus; numbers that need joins with labels and business
  events come from `eval_db`.
- Compose: this slice adds `GRAFANA_EVAL_DB_PASSWORD=${GRAFANA_EVAL_DB_PASSWORD:-<local default>}` to the `grafana`
  service in `platform-core/infra/docker-compose.yaml`. The datasource reads it as `$__env{GRAFANA_EVAL_DB_PASSWORD}`.
  The `eval_dash` views and the `eval_ro` role (SELECT on those views only) are created by the `eval-labeling-service`
  migrations; the local default must equal the password set there. No `depends_on` on postgres is added.
- Guardrails per arm come from `eval_dash.ab_arm_metrics` (error_rate, p95_latency_ms, token_cost), not from
  Prometheus, although the per-arm counter `eval_assistant_replies_total{arm}` is pinned. Why: one source, one time
  base: business and guardrail panels share the same daily buckets, arm set and "No data" rule, so a winner is read
  across without joining two datasources. Prometheus stays the source for the guard dashboard only.
- Dashboard constants (in the JSON, not read from data): guard latency budget 0.8 s; low-sample threshold 20
  compared traces; A/B latency breach 20 % relative to arm `control`; refresh 1 m.

## Data contract this slice reads (to be provided by other slices)

Views in schema `eval_dash` (eval-labeling-service). Only the view names and the `ab_arm_metrics` columns are pinned in
`interfaces.md`; the other column lists below are what this slice assumes (`ts timestamptz`) and are verified in task 1.9:

| view | columns |
|---|---|
| `l1_pass_rate` | ts, feature, scenario, passed, total |
| `judge_pass_rate` | ts, judge, criterion, passed, total |
| `judge_human_agreement` | ts, judge, fail_precision, fail_recall, n_traces |
| `labeler_reliability` | ts, labeler_pseudonym, gold_accuracy, self_consistency, kappa, n_labels, weight |
| `ab_arm_metrics` (pinned) | arm, day (date), replies, card_click_rate, add_to_cart_rate, error_rate, p95_latency_ms, token_cost |

Prometheus series (eval-inline-guard, pinned):

- `eval_guard_decisions_total{feature,mode,outcome}`, outcome one of `pass|fail|regenerated_pass|safe_answer|guard_error`
- `eval_guard_duration_seconds_bucket` (guard call only) and `eval_guard_regenerate_duration_seconds_bucket`, both with
  labels `feature` and `mode` (pinned)

`eval_assistant_replies_total{arm}` is not used (see Decisions). Feature `general` has mode `flag`: it never produces
`safe_answer`, but its `fail` and `guard_error` rates appear in the outcome panels.

## Panel rules

- Rates divide by total in SQL with `NULLIF(total,0)` (A/B: by `replies`); an empty window shows "No data", never 0 %.
  Time filter: `$__timeFilter(ts)` on the `ts` views, `$__timeFilter(day)` on `ab_arm_metrics` (`day` is a date).
- Judge-human precision and recall are already weighted by labeller reliability inside
  `eval_dash.judge_human_agreement`; the dashboard shows the columns as they are and does no weighting.
- Tooltip of the L1 and judge series shows `passed` and `total` next to the rate.
- A/B panels are named "Card click rate", "Add-to-cart rate", "Error rate", "P95 latency", "Token cost". The "P95 latency"
  query computes a column `breach` in SQL: 1 when the arm is not `control` and its p95_latency_ms exceeds 1.2 times the
  `control` p95_latency_ms of the same day (20 % relative), else 0. Grafana cannot colour one field by another
  field's value, so `breach` is drawn as red points on a hidden 0-1 axis (human decision 2026-12-11). Only latency has
  a breach rule.
- Guard p95 panel draws a threshold at 0.8 s and colours it red above; only `mode="hold"` series are compared
  with the budget. Outcome-rate panels include every feature, `flag` ones too.
- A/B dashboard: business panels on the left, guardrail panels on the right, each with the same arm legend so a
  winner is read across.
- Labeller panel shows a table (pseudonym, kappa, gold accuracy, self-consistency, weight) with weight 0
  highlighted.

## Risks

- Views missing at first start: panels show an error, nothing else breaks.
- Metric label drift in team-ai: caught by the e2e scenario that checks each panel query returns series on a seeded
  stack.
