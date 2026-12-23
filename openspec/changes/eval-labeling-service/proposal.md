## Why

The initiative `llm-eval-platform` needs one place that owns labelling tasks, queues, labels, labeller reliability,
judge-human agreement, L1 run history and A/B aggregates, and that enforces blinding and the synthetic-only filter
on the server. No such service exists. This slice creates `team-eval` (Go, go-sdk v1, own Postgres `eval_db`).

initiative: llm-eval-platform

## What Changes

- New repo directory `team-eval` mirroring `audit` layout (`cmd/server`, `internal/{app,config,rpc,store,...}`,
  `store/migrations`, a `team-eval-migrate` job, Dockerfile, Makefile, FEATURES.yaml owned by the e2e author).
  gRPC port 50067, gateway upstream key `UPSTREAM_EVAL_ADDR`.
- Implements the `platform.eval.v1` services published by `eval-contract`: `LabelingService` (NextTask, SubmitLabel),
  `EvalAdminService` (CreateBatch, GetBatchReport, ListLabelerStats, GetJudgeAgreement, ListReviewItems,
  ResolveReviewItem, RecordEvalRun), `FeedbackService` (RecordAssistantFeedback).
- Snapshot: a poller stores metadata of EVERY assistant trace (including `question_hash`, an HMAC of the normalised question, never text) in `eval_trace_snapshots` (idempotent, text only for batch-selected traces, copied gold-pool items and review items) and refreshes judge scores each poll; batches sample from it.
- Batches: random stratified sampling (equal quota per feature x scenario stratum), a per-labeller shuffled queue.
- Blinding: the task view carries question, answer, cards, context and nothing else; a principal holding `eval.label` and lacking `eval.admin` only reaches
  traces tagged `synthetic`.
- Hidden controls (gold, self-repeat, double-assignment), count round(ratio x ordinary tasks) (doubles: round(double_ratio x size)), at random positions; gold = hand-written set + consensus only (no admin promotion).
- Per-labeller reliability (gold accuracy, self-consistency, Cohen's kappa); below threshold the label weight is 0.
- Judge-human precision and recall of `fail` per judge, reliability-weighted.
- Batch labels written back to Langfuse as CATEGORICAL `human_<criterion>` scores (`pass|fail`) with the pseudonym in metadata `labeller`.
- Covert sources: moderator review items (Langfuse tag `guard_fail` polled, plus sampled replies), buyer thumbs via
  `RecordAssistantFeedback` with a server-side consent check, behaviour labels and A/B aggregates (consented events only) from the
  team-analytics Parquet export joined on `impressionId` = `request_id`; a daily consent-withdrawal sweep deletes covert labels.
- `RecordEvalRun` stores L1 summaries (scope `eval.run`, `service-team-ai` only); Prometheus metrics; schema `eval_dash` with five views and role `eval_ro` for dashboards; label retention and `UserErased` deletion.
- Compose service `team-eval-svc` + `team-eval-migrate` in `docker-compose.services.yaml`, database `eval_db` and
  role in `platform-core/infra`.

## Capabilities

### New Capabilities
- `eval-snapshot`: trace snapshot poller, judge score refresh, text copy only for selected traces.
- `eval-batches`: batch creation, stratified sampling, GetBatchReport, shuffled queues, NextTask, SubmitLabel.
- `eval-blinding`: blind task view, synthetic-only filter, role-based audience.
- `eval-controls`: hidden control items and per-labeller reliability and weights.
- `eval-judge-agreement`: judge-human precision/recall and Langfuse write-back.
- `eval-covert`: moderator review items, buyer feedback, consent-withdrawal sweep, behaviour labels, A/B aggregates.
- `eval-service-ops`: RecordEvalRun, metrics, dashboard read contract (`eval_dash`, `eval_ro`), retention, erasure.

### Modified Capabilities
none

## Impact

- New: `contexts/ai/eval/**`; `docker-compose.services.yaml` (shared with eval-gateway-routes); `platform-core/infra`
  (database and role provisioning); `platform-e2e/tests/e2e/features/eval/*.feature` and steps.
- Consumes: Langfuse public API (tags `assistant`, `synthetic`, `guard_fail`, `guard_error`, `feature:<id>`, `scenario:<id>`, `arm:<id>`; metadata `request_id`, `feature`, `arm`, `guard_verdict`, `gold_verdict`) (traces read, scores write/delete), identity `ConsentLookupService.GetUserConsent` (service-only), Kafka
  `identity.events/UserErased`, team-analytics Parquet export directory, `platform/eval/v1` generated stubs.
- No change to other services' code.

## Non-goals

Gateway routes and scope gates (`eval-gateway-routes`), UI, judges, the inline guard, L1 runner, Grafana panels.
Fine-tuning from edited answers (stored only).

## Non-functional requirements

- `NextTask` p95 <= 200 ms at 50 concurrent labellers and a 1000-item queue; Langfuse is never called on that path
  (traces are snapshotted into `eval_db` by the poller and at batch build time).
- `SubmitLabel` p95 <= 300 ms; the Langfuse write-back is asynchronous and retried (at-least-once, idempotent on
  score id) and reaches Langfuse within 30 s of the submit when Langfuse is up, so a Langfuse outage never fails a submit.
- `CreateBatch` for 500 items completes in <= 30 s or fails with a clear error; Langfuse read page size and total
  timeout are settings.
- Availability: team-eval needs only Postgres to serve NextTask and SubmitLabel; the
  analytics pull and Langfuse poll degrade independently, with a failure counter, and never crash the process.
- Limits: critique <= 2000 chars (required on FAIL), edited_answer <= 8000 chars, review reason <= 2000 chars (all text limits in Unicode code points), request_id 1..128, batch size 1..500,
  each ratio 0..0.5, page size <= 100, task context <= 16 KiB.
- Settings (all env): `EVAL_REAL_LABEL_RETENTION_DAYS` (default 90), `EVAL_MIN_GOLD_ACCURACY` (0.8),
  `EVAL_MIN_SELF_CONSISTENCY` (0.8), `EVAL_MIN_KAPPA` (0.4), `EVAL_MIN_CONTROL_SAMPLES` (5),
  `EVAL_LANGFUSE_POLL_INTERVAL` (60 s), `EVAL_CONSENT_SWEEP_INTERVAL` (24 h), `EVAL_ANALYTICS_PULL_INTERVAL` (300 s), `EVAL_REVIEW_SAMPLE_RATE` (0.05),
  `EVAL_PSEUDONYM_KEY`, `EVAL_USER_HMAC_KEY` (equals team-ai `LANGFUSE_USER_ID_HMAC_KEY`), `EVAL_RO_PASSWORD` (default `eval_ro_local`).

## Data classification

| Field | Class | Purpose | Basis | Retention |
|---|---|---|---|---|
| Trace snapshot row, real (ids, tags, feature, arm, guard_verdict, latency, token cost, timestamp, HMAC user id, `question_hash`), no text | pseudonymous personal | feedback ownership, behaviour join, A/B guardrails, sampling | legitimate interest | `EVAL_REAL_LABEL_RETENTION_DAYS`; erased on UserErased |
| Text copy (question, answer, context), real, only for selected traces | personal (redacted text) | labelling | legitimate interest, admin only; team-ai regex-redacts email, card, phone, secret and national ID numbers (names and addresses are not masked) | expires with the trace: `EVAL_REAL_LABEL_RETENTION_DAYS` |
| Card facts copied with the text (trace `output.cards`: listing id, title, price, currency, image url) | non-personal (listing data, not personal data; titles pass team-ai's `RedactionPolicy`) | grounding evidence for labellers | no personal data | with the text copy |
| Trace snapshot, synthetic | none | labelling | no personal data | kept |
| HMAC user id on a real trace | pseudonymous personal | feedback ownership check, erasure | same as above | with the trace |
| Labeller internal id (identity user id) | personal | attribution, reliability | contract role | account lifetime; labels on synthetic kept with the id |
| Labeller pseudonym (HMAC of id with `EVAL_PSEUDONYM_KEY`) | pseudonymous | Langfuse score author, `eval_dash.labeler_reliability` | same | with the label |
| Critique, edited answer, verdict on a real trace | may hold personal text | labelling output | admin task | with the trace |
| `eval_judge_scores` (judge verdict and critique per trace; critique is free text derived from real buyer traces when the trace is real) | may hold personal text | judge-human agreement | legitimate interest, same as trace snapshots | expires with the trace (`EVAL_REAL_LABEL_RETENTION_DAYS`, local default 90); deleted on UserErased and retention purge together with the trace |
| Buyer thumbs (request_id, helpful, HMAC user id, identity user id) | personal | quality signal; identity user id only to re-verify consent | analytics consent, checked per write and by the daily sweep, deleted on withdrawal | `EVAL_REAL_LABEL_RETENTION_DAYS`; erased on UserErased |
| Pending buyer votes (request_id, identity user id, HMAC user id, verdict, expiry) | personal | hold a vote cast before its snapshot; identity user id for the label and consent re-verification, HMAC for the ownership check on attach | analytics consent, checked at the vote and by the daily sweep | `EVAL_PENDING_FEEDBACK_TTL` (default 24 h), then swept; deleted on attach, owner mismatch, withdrawal and UserErased |
| Erasure tombstone (`eval_erased_users`: HMAC user id of an erased buyer, created time; never the raw id) | pseudonymous personal | stop re-ingesting the erased buyer's traces still held in Langfuse | legal obligation (erasure) | kept so the erasure stays effective; holds nothing but the HMAC |
| Review item trace time and HMAC user id (`eval_review_items.trace_ts`, `user_hmac`) | pseudonymous personal | retention and erasure of review items without a snapshot | same as the trace snapshot | with the review item (expires with the trace; erased on UserErased) |
| Behaviour labels (impressionId joined, identity user id) | personal | weak labels; identity user id only to re-verify consent | analytics consent, consented events only, deleted on withdrawal | same |
| A/B aggregates | aggregate, no ids | metrics | n/a | kept |
| L1 run summaries | none | history | n/a | kept |

Logs carry no user id, trace text, critique or labeller id; only pseudonyms, counts and opaque task ids.

## Threat model

- Assets: real buyer traces, labeller identity, gold answers, reliability weights, consent state.
- Abuse cases: a `labeler` enumerates task ids to reach a real trace; a labeller infers controls (gold/repeat) from
  task shape or timing; a client forges `synthetic`; a buyer rates another buyer's reply or rates without consent;
  a labeller reads the judge verdict, arm or model; a labeller pushes labels into another's queue; a buyer probes request ids to learn whether a reply exists or to trigger consent lookups for others (ownership checked first, uniform NOT_FOUND); replayed
  `UserErased`; a Grafana reader (`eval_ro`) reaches critiques, base tables or real identities, or writes.
- Authz rule: the principal comes from the gateway-forwarded identity; `LabelingService` needs `eval.label`,
  `EvalAdminService` needs `eval.admin` except `RecordEvalRun`, which needs `eval.run` (held only by `service-team-ai`; admins are denied),
  `FeedbackService` needs `ai:use`; consent is read as `service-team-eval` with `consent.read` through `ConsentLookupService.GetUserConsent`. The audience filter is applied in the store query, not after it. Every other reason a task is
  unavailable yields the same NOT_FOUND. Controls are not distinguishable by task id, field set or ordering.
