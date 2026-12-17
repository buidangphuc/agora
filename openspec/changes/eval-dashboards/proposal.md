## Why

The LLM eval platform produces five kinds of signal: Level 1 pass rates, judge verdicts, human labels with
judge-human agreement, labeller reliability, and inline-guard and A/B measurements. Today the existing Grafana
(11.0.0, Prometheus datasource only) shows none of them, and the A/B winner rule (business metrics first,
guardrails must hold) needs both side by side. Without one overview, drift in a judge or a labeller, or a guard
that eats its latency budget, goes unseen.

initiative: llm-eval-platform

## What Changes

- Provisioned Grafana folder "LLM eval" with six dashboards, as JSON in
  `platform-core/infra/observability/grafana/provisioning/dashboards/llm-eval/`:
  1. L1 pass rate per feature over time.
  2. Judge pass rate per criterion.
  3. Judge-human alignment: precision and recall of "fail" per judge.
  4. Labeller reliability: gold accuracy, self-consistency, Cohen's kappa, labeller shown by pseudonym.
  5. Inline guard: fail, regenerated_pass, safe_answer and `guard_error` rates, for hold and flag features alike, guard latency p95 against the 800 ms
     budget, regeneration latency in its own panel.
  6. A/B arms: business metrics (suggested-card click rate, add-to-cart after reply) next to guardrails
     (error rate, p95 latency, token cost; columns `error_rate`, `p95_latency_ms`, `token_cost`) for each arm.
- New dashboard provider `dashboards/llm-eval.yml`; existing `datasources/datasources.yml` gains a pinned `uid`
  on Prometheus and a new read-only PostgreSQL datasource `EvalDB` (uid `eval-db`, database `eval_db`, role
  `eval_ro`, password from `GRAFANA_EVAL_DB_PASSWORD`).
- A checker script `platform-core/infra/observability/check_dashboards.py` (parse, uid, datasource and query
  rules) run in the local gate.
- `platform-core/infra/docker-compose.yaml`: the `grafana` service gets `GRAFANA_EVAL_DB_PASSWORD` and the explicit auth settings above (local default
  equal to the `eval_ro` password set by the `eval-labeling-service` migrations); no `depends_on` is added, so a
  missing `eval_db` never blocks Grafana. Provisioning is already mounted at `/etc/grafana/provisioning`.

## Capabilities

### New Capabilities
- `eval-dashboards`: the provisioned "LLM eval" folder, its datasources and its data-access rules.

### Modified Capabilities
none

## Impact

- `platform-core/infra/observability/grafana/provisioning/{datasources,dashboards}/**`,
  `platform-core/infra/observability/check_dashboards.py` (+ its test), `platform-core/infra/docker-compose.yaml`
  (grafana environment only). FEATURES.yaml is left to the e2e author.
- `platform-e2e`: a feature `eval_dashboards` that drives the Grafana HTTP API.
- Consumed from other slices, names pinned in `plans/llm-eval-platform/interfaces.md` (see `design.md`): the `eval_dash`
  read views and the `eval_ro` role, created by the `eval-labeling-service` migrations; the guard metrics, emitted by
  `eval-inline-guard`. This slice does not create the role or the views; it only wires the datasource and the password.
- depends_on: `eval-labeling-service`, `eval-inline-guard`.

## Non-goals

Alert rules, Langfuse's own dashboards, editing data from Grafana, staging or prod Grafana deployment, a Grafana
upgrade, and panels for `StreamChat`.

## Non-functional requirements

- Fresh stack: Grafana starts healthy with zero provisioning errors in its log; all six dashboards and both new
  datasource entries exist 30 s after `/api/health` answers 200.
- Load time (non-gating): each dashboard's panel queries return in at most 3 s on a local eval_db with 100 000 label
  rows and 30 days of history. The e2e step records the timing and reports it; it never fails the gate. Every Postgres
  query has a time-range filter and uses the views only (gating, checker).
- Gating, checked by `check_dashboards.py`: default time range 30 days (`now-30d`) for Postgres dashboards and 6 hours
  (`now-6h`) for the Prometheus dashboard; `refresh` is "1m" or slower (not "5s", "10s" or "30s").
- Gating, checked by `check_dashboards.py` on `datasources.yml`: the `eval-db` entry has `jsonData.maxOpenConns` 5 and a
  query timeout of 10 s (`jsonData.timeout` 10); read-only is enforced by the `eval_ro` role (e2e scenarios).
- Availability: a missing `eval_db` or Prometheus affects only its own panels (panel error), never Grafana startup
  or the other dashboards.

## Data classification

| Field shown | Class | Purpose | Basis | Retention |
|---|---|---|---|---|
| labeller pseudonym (`labeler_pseudonym`) | personal (pseudonymous) | judge who is reliable, weight labels | legitimate interest of the platform operator; contractors are told their reliability is measured | follows the label (eval_db); Grafana stores no copy |
| gold accuracy, self-consistency, kappa per labeller | personal (performance data about a pseudonym) | same | same | same |
| aggregates by feature, criterion, judge, arm | not personal | quality and A/B decisions | n/a | n/a |

Dashboards never show the internal labeller id, a buyer id (raw or HMAC), a trace id, question or answer text, a
critique, or an edited answer. Grafana keeps no query results; its database holds only the provisioned JSON.
Retention of labels on real traces ends with the trace (`EVAL_REAL_LABEL_RETENTION_DAYS`), and the views follow
it, so an erased user's labels leave the dashboards at the next refresh.

## Threat model

- Assets: eval_db contents (labels, critiques, real-trace text), labeller identity, the Grafana admin login.
- Abuse cases: (1) a dashboard author or SQL panel reads base tables with real-trace text or the internal
  labeller id; (2) a panel or the Explore view writes or drops data in eval_db; (3) the labeller pseudonym is
  de-anonymised through a join or a label; (4) the datasource password is committed; (5) a heavy query takes
  eval_db down.
- Authz rule: the `eval_ro` role has SELECT on schema `eval_dash` views only, no access to base tables, no write
  privilege, a statement timeout, and a connection limit. Views expose pseudonyms, never internal ids. Grafana keeps sign-up and anonymous access off (`GF_USERS_ALLOW_SIGN_UP=false`, `GF_AUTH_ANONYMOUS_ENABLED=false` set explicitly in compose), so only logged-in Grafana users reach the folder; the datasource
  password comes from the environment, not the repository. A labeller or buyer has no Grafana account.
