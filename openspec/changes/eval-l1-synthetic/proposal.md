## Why

The shopping assistant (`AIService.ShoppingAssistant`) is gated today by one groundedness file and one global pass rate
in `team-ai/scripts/run_eval.py`. A regression in "no result" or "out of scope" answers, a leaked listing id, or an
invented price can hide behind a high average. There is also no volume of realistic questions to feed the judges and
the human labellers: `platform-langfuse` has one 10-item mock dataset and its experiment runner talks to
`ChatService.StreamChat`, not to the assistant. This change gives every commit a Level-1 assertion suite per feature
and scenario, keeps its history in team-eval, generates about 50 synthetic questions per feature and scenario, and
sends them straight to team-ai as the service principal `service-eval-synth` so the traces are tagged `synthetic` and
can be labelled blind.

initiative: llm-eval-platform

## What Changes

- **team-ai, L1 suite.** Extend `scripts/run_eval.py` and add `evals/assistant_l1.jsonl` plus
  `evals/assistant_l1_thresholds.json`. Cases are grouped by feature x scenario (`one_match`, `many_matches`, `no_match`,
  `out_of_scope`). Generic assertions run on every case: no raw id or PII, no price or stock the grounding lacks,
  answer language. `no_match` and `out_of_scope` cases offer no cards and fail when the reply shows a card or names a
  title from the case's `known_titles`. The summary reports a pass rate per feature. Each feature has a
  tolerated-failure rate in the thresholds file; the gate fails when any feature exceeds it (exact decimal comparison).
  Exit codes: 0 pass, 1 breach, 2 configuration error.
- **team-ai, run history.** After a run, the summary is posted directly over internal gRPC (`TEAM_EVAL_ADDR`) to team-eval
  `EvalAdminService.RecordEvalRun` as principal `service-team-ai` with scope `eval.run`, using the service-principal
  metadata pattern (`x-principal-id`, `x-principal-type`, `x-principal-scopes`) of team-order's upstream client. No token. The request carries only the pinned fields (`run_id`, `commit_sha`, `suite`, per-feature counters); no case ids.
  When `TEAM_EVAL_ADDR` is empty, team-eval is unreachable or rejects the call, the run logs a warning and the gate result
  is unchanged.
- **team-ai, generator.** New `python -m scripts.generate_cases`. It calls the LLM through `ModelRouter`
  (`llm-fake` by default) and writes about 50 inputs per feature x scenario to Langfuse datasets
  `assistant-<feature>-<scenario>` with item metadata `source=synthetic`. Generator items carry no expected verdict.
- **platform-langfuse, experiment runner.** `python -m langfuse_setup experiment --dataset assistant-<feature>-<scenario>`
  calls team-ai `AIService.ShoppingAssistant` directly over gRPC (`TEAM_AI_GRPC_ADDR`, not through the gateway) as
  principal `service-eval-synth` with scope `ai:use`. team-ai (eval-inline-guard) tags the trace `synthetic` iff the
  forwarded principal id is `service-eval-synth`. The runner sends `user_id` "" and no request id, reads `request_id` from the response,
  finds the Langfuse trace by metadata `request_id` and patches the tag `scenario:<id>` onto it; for hand-written gold items
  (`platform-langfuse/datasets/gold/*.jsonl`, expected verdict) it also patches metadata `gold_verdict`. It then waits for the binary judge verdicts (`pass`/`fail`,
  eval-binary-judges) and reports `pass_rates`. The existing `chat-mock` path
  through `StreamChat` is unchanged.
- Features covered (from the initiative's guard config): `price`, `stock`, `returns`, `cod`, `general`.
- No proto change here (`RecordEvalRun` and its request shape are pinned in `interfaces.md`, added by eval-contract). No new Kafka topic. No gateway change. No token issuance.

## Capabilities

### New Capabilities
- `assistant-l1-suite`: per-feature L1 assertions, tolerated-failure thresholds, run-history post.
- `assistant-synthetic-cases`: synthetic generator and the service-principal experiment run.

### Modified Capabilities
- None. (The experiment runner is specified in `add-langfuse-llm-observability`, which is not archived; this change
  adds a new capability for the assistant datasets instead of editing that one.)

## Impact

- `team-ai/scripts/run_eval.py`, new `team-ai/scripts/generate_cases.py`, new `team-ai/app/modules/ai/evals/` helpers
  (assertions, summary, run-history client), `team-ai/evals/*`, settings `TEAM_EVAL_ADDR`,
  `LANGFUSE_*` for the generator, `.env.example`, `Makefile` (`eval` target), `FEATURES.yaml`.
- `platform-langfuse/langfuse_setup/experiment.py`, `cli.py`, `settings.py` (`TEAM_AI_GRPC_ADDR`), tests, README.
- Hot file: the assistant module of team-ai is also edited by eval-inline-guard; this slice only reads it and runs
  after that slice.

## Non-functional requirements

- Timings below are informational budgets measured by the operator and are NOT gating, except where a scenario states a
  timing assertion (L1-POST-2, GEN-5, EXP-2, EXP-11).
- Hermetic gate: the L1 suite runs with no network, no Langfuse, no team-eval and no real model (gating: the suite passes
  with networking disabled). 200 cases finish in at most 60 s on the dev machine (non-gating).
- Run-history post: total time including the single retry is at most 3 s (hard deadline, gating via L1-POST-2). It never
  changes the exit code and retries at most once.
- Generator: 5 features x 4 scenarios x 50 items = 1000 inputs against `llm-fake` in at most 10 minutes, idempotent
  on re-run (no duplicate dataset items).
- Cost: no paid model call by default. The generator and the L1 suite use `llm-fake` or the deterministic replier
  unless an operator points `CHAT_MODEL` elsewhere.
- Experiment run: concurrency 1 as today, so 50 items finish in at most 15 minutes against `llm-fake`.

## Data classification

| Data element | Class | Purpose | Consent basis | Retention |
|---|---|---|---|---|
| L1 case inputs (`evals/*.jsonl`) | public | regression assertions | n/a, hand-written, no real user data | repo lifetime |
| L1 run summary posted to team-eval (run id, per-feature counts and tolerated rate, commit sha, suite name; no case ids) | internal | pass-rate history, dashboard | n/a, no personal data | kept in `eval_db` with the L1 history; retention is team-eval's setting |
| Synthetic inputs in Langfuse datasets | public (generated; no real user data; PII-shaped strings are dropped) | feed experiments and blind labelling | n/a | until the dataset is deleted |
| Synthetic traces (question, answer, cards) | internal | judging and labelling | n/a, no buyer involved | kept (labels on synthetic traces are kept per the initiative) |
| Principal metadata `service-team-ai` / `service-eval-synth` (id, type, scopes; no secret) | internal | identify the internal caller | n/a | per call, not stored by this slice |
| Judge verdicts, `gold_verdict` and `gold_criterion` (hand-written gold items only) on synthetic traces | internal | pass-rate reporting | n/a, no buyer involved | kept with the trace |

No buyer data is read or written by this slice. The generator prompt contains only feature and scenario labels, never
trace or user text.

## Threat model

| Asset | Abuse case | Mitigation / authz rule |
|---|---|---|
| The `synthetic` tag (labellers see only synthetic traces) | A buyer or script forges the tag so real traffic reaches contractors, or real traffic is hidden from moderators | The runner calls team-ai internally as `service-eval-synth`; the tag is decided by team-ai from the forwarded principal id only (eval-inline-guard). The gateway overwrites client-supplied principal metadata, so external clients cannot claim this principal. A buyer request yields no `synthetic` tag. The runner never registers or falls back to a buyer. |
| L1 history in team-eval | A low-privilege caller writes fake pass rates | `RecordEvalRun` requires scope `eval.run`, held only by `service-team-ai` and granted to no role (team-eval rule); a user principal is denied. A rejection is a warning, not a bypass of the gate. |
| Internal principal metadata | Reaching team-ai or team-eval gRPC ports from outside the cluster | Both addresses are internal-only (not published by the gateway); the runner and `run_eval.py` read them from env and never log metadata beyond principal id. |
| Synthetic dataset | Generator emits PII or a prompt injection that later reaches the judges or labellers | PII-shaped strings are dropped before the write; items go to the assistant as ordinary user text, which the assistant and the judge prompts already treat as data. |
| The gate | team-eval outage blocks every commit | The post is best-effort: warn and continue. |
