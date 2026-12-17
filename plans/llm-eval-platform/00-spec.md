# 00-spec — LLM eval platform for the shopping assistant
<!-- Applies "Your AI Product Needs Evals" (Hamel Husain, 2024) to agora: three eval levels, blind and
     covert human labelling, judge-human alignment, an inline guard and A/B arms. Built on
     add-langfuse-llm-observability (PR #133). "my call" marks a decision the planner made, for review. -->

initiative: llm-eval-platform

## Goal
Every change to the buyer shopping assistant (`AIService.ShoppingAssistant`: prompt, model, guard, retrieval)
is measured on three levels: cheap assertions on every commit, binary judge and human labels on traces, and
A/B arms with business metrics. Human labels are collected blind, with hidden control items, and from covert
product signals, so the platform measures how far each judge and each labeller can be trusted. A small judge
model validates high-risk answers before they reach the buyer.

## User stories
- **Contractor labels synthetic traces blind.** Given a `labeler` account, When it opens the labelling screen,
  Then it gets one task at a time from a randomly sampled, shuffled queue of synthetic traces only. It sees the
  question, the answer, the listing cards and the grounding context. It never sees the judge verdict, the
  source, the A/B arm or the model. It submits pass/fail, a critique, and optionally an edited answer.
  Edge: a task id belonging to a real trace → not found.
- **Hidden control items.** When a batch queue is built, gold items (known verdict), repeats of the labeller's
  own earlier items and items double-assigned to a second labeller are mixed in at random positions,
  indistinguishable from ordinary items. Gold accuracy, self-consistency and pairwise Cohen's kappa are computed
  per labeller. Edge: a labeller below the reliability threshold keeps labelling, but their labels weigh 0.
- **Moderator labels real traces.** An `admin` (moderator) queue may hold real traces (PII-redacted, HMAC user
  id) and synthetic ones, under the same blinding rules.
- **Covert labels.** (a) In the admin moderation screen, assistant answers appear as an ordinary item type
  next to listings, and approve/reject maps to pass/fail. (b) Buyers with analytics consent see thumbs up/down
  under an assistant reply. (c) Post-reply behaviour (click on a suggested card, add-to-cart, same question
  asked again in the session) yields weak labels. All three are stored as labels with mode `covert` and their
  source.
- **Judge alignment.** Each judge's verdicts are compared with reliability-weighted human labels on the same
  traces. Precision and recall of "fail" per judge (not raw agreement) are reported over time.
- **Inline guard.** Given a feature configured `hold` (price, stock, returns, COD), When the answer is
  generated, Then the small judge validates it before the response is returned. On fail it regenerates once with
  the critique. If that still fails, it returns the feature's fixed safe answer and tags the trace `guard_fail`
  for the moderator queue. Given a feature configured `flag` (general advice), Then the reply returns at once,
  the guard runs after it, and a fail only tags the trace. (Unary RPC: no stream/replace path. My call: `flag`
  replaces the earlier `stream` mode.)
- **Level 1 on every commit.** The assertion suite runs in the local team-ai gate, grouped by feature × scenario
  (one match / many / none / out of scope) plus generic checks: no raw ids or PII, no price or stock that the
  grounding lacks, answer language. It posts its pass rate per feature to team-eval for history.
- **Synthetic cases.** The generator produces about 50 inputs per feature × scenario through team-ai's model
  router (llm-fake by default) into Langfuse datasets. The experiment runner sends them through the gateway as
  the service principal `service-eval-synth`. team-ai tags a trace `synthetic` only when the forwarded principal
  is that service, so a client cannot forge the tag. (My call.)
- **A/B arms.** A Flipt variant flag picks the arm per buyer (sticky by HMAC user id, since ShoppingAssistant has
  no session; my call). The arm can change the prompt version, the model target, the guard config or the
  retrieval params, and it is recorded on the trace. The winner is picked on business metrics: suggested-card
  click rate and add-to-cart after the reply. The guardrails must hold: judge and human error rate, p95
  latency, token cost, guard regenerate/fallback rate.
- **Overview.** A Grafana folder shows the L1 pass rate, judge pass rate, judge-human precision/recall,
  labeller reliability, the guard rate, and A/B business metrics next to their guardrails.

## Non-goals
- Fine-tuning the chat model or the judges (edited answers are only stored).
- Contractors ever seeing real buyer traces.
- `StreamChat` (no client uses it). Its `chat` judge rules stay as they are.
- A generic labelling product for other domains.
- Staging/prod rollout (local first; deploy follow-ups recorded per slice).

## Architecture decisions
- New Go service `team-eval` (go-sdk v1, own Postgres `eval_db`) owns tasks, queues, labels, reliability,
  agreement, L1 run history and A/B aggregates — Why: user decision; blinding and the synthetic-only filter are
  server rules in one place.
- Langfuse stays the trace store. team-eval reads assistant traces from it and writes human labels back as scores
  `human_<criterion>`, with the labeller as a pseudonym — Why: judges and humans side by side on one trace.
- Judges emit `{verdict: pass|fail, critique}`, both in the offline Langfuse evaluators (rules retargeted to tag
  `assistant`) and in the inline guard — Why: user decision; same scale as human labels.
- The inline guard runs in team-ai and calls the judge target through the model router (`JUDGE_CHAT_MODEL`,
  llm-fake locally) — Why: "LLM calls go through team-ai"; the Langfuse evaluators stay the only exception.
- The feature of a reply is decided by rules over the grounding result (cards present, price/stock fields cited,
  COD/returns keywords). Configuration is a per-feature map {mode: hold|flag, safe_answer} — Why: user decision,
  deterministic, no extra LLM call on the hold path.
- The reply key is the existing `ShoppingAssistantResponse.request_id`, already sent by the frontend as
  `impressionId` in the AI analytics beacons — Why: no new id; covert behaviour labels join on it. (My call.)
- `labeler` is a new role, created by an admin through a new `AccountAdminService.CreateLabeler` (audited; the
  account has only that role) with scope `eval.label`. Admins get `eval.label` and `eval.admin` — Why: user decision.
- Buyer thumbs: team-eval checks analytics consent server-side through a new service-only identity read,
  instead of trusting the client — Why: PII rule; the frontend gate alone is forgeable. (My call.)
- Guard-failed traces reach the moderator queue by team-eval polling Langfuse for tag `guard_fail`, not via a
  Kafka event — Why: team-ai has no producer or outbox; the trace is already the record. (My call.)
- The admin moderation screen merges team-eval items into its view client-side; team-domain is unchanged — Why:
  keeps the slice table; the listing queue stays listing-only. (My call.)
- Business metrics and behaviour labels: team-eval periodically reads the team-analytics Parquet export (as
  featurestore does), aggregates by arm and by `impressionId`, and stores them in `eval_db` — Why: user decision.
- Dashboards in the existing Grafana: the Prometheus datasource plus a read-only Postgres datasource on
  `eval_db` — Why: user decision.
- L1 stays in team-ai `run_eval` (the local gate), and each run's summary is posted to team-eval — Why: there is
  no other CI.

## Contracts
```proto
// platform/eval/v1/eval.proto — new package, service team-eval
service LabelingService {                                              // eval.label
  rpc NextTask(NextTaskRequest) returns (NextTaskResponse);            // blind view; labeler: synthetic only
  rpc SubmitLabel(SubmitLabelRequest) returns (SubmitLabelResponse);
}
service EvalAdminService {                                             // eval.admin
  rpc CreateBatch(CreateBatchRequest) returns (CreateBatchResponse);   // size, strata, audience, mode, gold/repeat/double ratios
  rpc GetBatchReport(GetBatchReportRequest) returns (GetBatchReportResponse);
  rpc ListLabelerStats(ListLabelerStatsRequest) returns (ListLabelerStatsResponse);
  rpc GetJudgeAgreement(GetJudgeAgreementRequest) returns (GetJudgeAgreementResponse);
  rpc ListReviewItems(ListReviewItemsRequest) returns (ListReviewItemsResponse);   // covert moderator items
  rpc ResolveReviewItem(ResolveReviewItemRequest) returns (ResolveReviewItemResponse);
  rpc RecordEvalRun(RecordEvalRunRequest) returns (RecordEvalRunResponse);         // service principal (L1 history)
}
service FeedbackService {
  rpc RecordAssistantFeedback(RecordAssistantFeedbackRequest) returns (RecordAssistantFeedbackResponse); // ai:use
}
message BlindTask { string task_id = 1; string question = 2; string answer = 3; repeated string cards = 4; string context = 5; }
message SubmitLabelRequest { string task_id = 1; Verdict verdict = 2; string critique = 3; string edited_answer = 4; }
message RecordAssistantFeedbackRequest { string request_id = 1; bool helpful = 2; }
enum Verdict { VERDICT_UNSPECIFIED = 0; PASS = 1; FAIL = 2; }

// platform/identity/v1/identity.proto
service AccountAdminService { rpc CreateLabeler(CreateLabelerRequest) returns (CreateLabelerResponse); } // admin, audited
// + one service-only consent read held by service-team-eval
```
Existing contracts consumed unchanged: `identity.events/UserErased`, `AIService.ShoppingAssistant` (`request_id`), AI analytics beacons
(`impressionId`), the team-analytics Parquet export, the Flipt evaluation API, the Langfuse public API, and the
moderation screen in team-frontend-admin.

## Capabilities → slices
| capability (user-observable) | slice id (= OpenSpec change) | owner | depends_on | uses / provides | repos touched |
|---|---|---|---|---|---|
| eval/identity contracts, scopes | eval-contract | platform-core | – | provides: eval.v1, CreateLabeler, consent read, eval scopes | platform-core |
| labeler accounts, consent read | eval-labeler-role | team-identity | eval-contract | uses: CreateLabeler, consent read | team-identity |
| blind queues, controls, reliability, agreement, analytics pull | eval-labeling-service | team-eval | eval-contract | provides: Labeling/EvalAdmin/Feedback services | team-eval (new), compose, platform-core infra |
| gateway routes and scope gates | eval-gateway-routes | team-gateway | eval-contract | uses: eval.v1 | team-gateway |
| binary judges on assistant traces | eval-binary-judges | platform-langfuse | – | – | platform-langfuse, platform-e2e (llm-fake) |
| inline guard, feature rules, A/B arms, synthetic tag | eval-inline-guard | team-ai | eval-contract | uses: Flipt flags | team-ai |
| L1 suite, synthetic generator, run history | eval-l1-synthetic | team-ai | eval-inline-guard, eval-labeling-service | uses: RecordEvalRun | team-ai, platform-langfuse (experiment principal) |
| labelling screen, covert review in moderation | eval-admin-labeling-ui | team-frontend-admin | eval-gateway-routes | uses: LabelingService, EvalAdminService | team-frontend-admin |
| thumbs under assistant replies | eval-buyer-feedback | team-frontend | eval-gateway-routes | uses: FeedbackService | team-frontend |
| Grafana eval overview | eval-dashboards | platform-core | eval-labeling-service | – | platform-core (observability) |

Hot files edited by more than one slice (initiative-build serialises those slices):
- `team-ai/app/bootstrap/services.py`, the assistant module — eval-inline-guard, eval-l1-synthetic
- `docker-compose.services.yaml` — eval-labeling-service, eval-gateway-routes

## Out of initiative
- Rebase onto main after PR #133 merges.

## NFR and data (initiative level; each slice's proposal.md refines them)
- NFR:
  - `flag` features: p95 latency unchanged (≤ 50 ms over guard off).
  - `hold` features: guard ≤ 800 ms p95 on top of generation; past it the guard times out (treated as pass, tagged `guard_error`).
    The one regeneration on fail is measured separately, outside this budget.
  - A guard error or timeout never fails a reply (it is treated as pass and tagged `guard_error`).
  - NextTask p95 ≤ 200 ms.
- Personal data:
  - Real traces (redacted text, HMAC user id) are visible to `admin` only.
  - Labeller identity is stored as an internal id and written to Langfuse as a pseudonym.
  - Buyer thumbs and behaviour labels are used only with analytics consent, checked server-side.
  - Retention: labels, critiques and edited answers on a real trace expire with that trace. The retention
    is a setting (`EVAL_REAL_LABEL_RETENTION_DAYS`, default 90 locally); the prod value is a DPO decision at
    deploy. Labels on synthetic traces are kept. On `identity.events/UserErased`, team-eval deletes the labels,
    feedback and review items tied to that user's traces.
- Risk routing expected: auth (new role, RPC, scopes), pii (real traces to moderators, buyer feedback, consent), proto.

## Conventions
- New Go service mirrors an existing go-sdk v1 service (e.g. team-audit layout, migrate job).
- Every LLM call outside the Langfuse evaluators goes through team-ai's router. `llm-fake` is the default.
- Blinding and the synthetic-only filter are server rules with unit tests. The UI only renders what it gets.
- Each slice gets e2e in platform-e2e, run in a feature env via `agora_env.py`. Heavy builds go through `buildlock.sh`.

## Locked
2026-11-30 — Confirmed by Bùi Đăng Phúc. Scope: ShoppingAssistant only; new Go service team-eval (eval_db); binary judges; per-feature guard hold|flag (800 ms p95, regenerate once then safe answer); labeler role created by admin (synthetic traces only); three labelling modes (blind, hidden controls, covert); A/B via Flipt, winner on business metrics with error/latency/cost guardrails; Grafana overview; label retention follows the trace, DPO sets prod.
