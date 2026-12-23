## Why

The buyer shopping assistant (`AIService.ShoppingAssistant`, unary) answers questions about price, stock, returns and
cash on delivery from a model. A wrong answer on those topics costs money or trust, and nothing validates it before it
reaches the buyer. The initiative `llm-eval-platform` adds a small judge that checks high-risk answers inline, A/B arms
to compare prompt, model, guard and retrieval changes, and a trace tag that keeps synthetic eval traffic apart from real
buyers. This slice is the team-ai half of that.

initiative: llm-eval-platform

## What changes

- Rule-based feature classification of each reply from the grounding result: `price`, `stock`, `returns`, `cod`,
  `general`. No LLM call.
- A per-feature guard config `{mode: hold|flag, safe_answer}` (setting `ASSISTANT_GUARD_CONFIG`, JSON; default: price,
  stock, returns, cod = `hold` with the four Vietnamese safe answers pinned in `plans/llm-eval-platform/interfaces.md`
  used as config defaults; general = `flag`, no safe answer; guard off when `ASSISTANT_GUARD_ENABLED=false`). Startup
  still fails on an empty `safe_answer` for a `hold` feature.
- Guard judge call through the existing model router role `judge` (`JUDGE_CHAT_MODEL`, `llm-fake` locally) returning
  `{verdict: pass|fail, critique}`.
  - `hold`: judge before the reply is returned, 800 ms budget; fail → one regeneration with the critique → still fail →
    the feature's fixed safe answer + trace tag `guard_fail`; timeout or error → pass + trace tag `guard_error`.
  - `flag`: reply returned at once, judge runs afterwards as a background task; a fail only adds tag `guard_fail`.
- A/B arms from a Flipt variant flag (Flipt URL `RECS_FLIPT_URL`, reused; flag key `ASSISTANT_ARM_FLAG`, default
  `assistant-arm`), sticky per HMAC user id; no principal means control. A variant
  attachment may set `prompt_version`, `model_target`, `guard_config` and `retrieval` (page size, max cards). The arm
  key and variant are recorded in the trace metadata.
- Trace tag `synthetic` set if and only if the forwarded principal has type `service` and id `service-eval-synth`. The experiment runner calls
  `AIService.ShoppingAssistant` by direct internal gRPC (no gateway) with that service principal and `ai:use`.
- The unary assistant call is traced to Langfuse with the existing `LangfuseLLMTracker` (in scope here), using the tag and
  metadata conventions pinned in `interfaces.md`: tags `assistant`, `synthetic`, `guard_fail`, `guard_error`,
  `feature:<id>`, `arm:<id>`; metadata `request_id`, `feature`, `arm`, `guard_verdict`. Feature ids are `price`, `stock`,
  `returns`, `cod`, `general`. `scenario:<id>` and `gold_verdict` belong to the runner (eval-l1-synthetic), not set here.
  `ShoppingAssistantResponse.request_id` stays the reply key.
- Prometheus metrics as pinned: `eval_guard_decisions_total`, `eval_guard_duration_seconds`,
  `eval_guard_regenerate_duration_seconds`, and a per-arm reply counter.
- No proto change, no new RPC or event. Flipt evaluation API and the router `judge` role already exist.

Out of scope: `StreamChat`, offline Langfuse evaluators (slice `eval-binary-judges`), L1 suite and synthetic generator
(slice `eval-l1-synthetic`), reading `guard_fail` tags (team-eval).

## NFR

- `flag` feature: the reply never waits for the judge. 2026-12-23, owner decision: the budget "p95 at most 50 ms above guard
  off" is dropped, together with its scenario; it had no automated test and no recorded number.
- `hold` feature: judge budget 800 ms p95 (`ASSISTANT_GUARD_TIMEOUT_MS`, default 800), hard timeout at that value. The one
  regeneration is measured separately and is bounded by the existing `LLM_TIMEOUT_SECONDS`.
- A guard timeout or error never fails the RPC and never adds more than the budget.
- Flipt lookup bounded by `RECS_FLIPT_TIMEOUT_MS`-style budget (`ASSISTANT_ARM_TIMEOUT_MS`, default 50); on timeout the
  request runs the control arm.
- Background `flag` checks are bounded (`ASSISTANT_GUARD_MAX_PENDING`, default 32); beyond it the check is skipped and
  counted, never queued without limit.
- Metrics (Prometheus, never labelled by user): `eval_guard_decisions_total{feature,mode,outcome}` with outcome
  `pass|fail|regenerated_pass|safe_answer|guard_error`; `eval_guard_duration_seconds{feature,mode}` and
  `eval_guard_regenerate_duration_seconds{feature,mode}` histograms; `eval_assistant_replies_total{arm}` counter;
  `eval_guard_skipped_total{feature}` counter for bounded-queue skips.

## Data classification

| Field | Class | Purpose | Basis | Retention |
|---|---|---|---|---|
| Principal id (raw) | personal | Arm stickiness input | Service operation | Never stored or logged; only its HMAC is used |
| HMAC user id (`LANGFUSE_USER_ID_HMAC_KEY`) | pseudonymous | Arm bucketing, Langfuse `user_id` | Legitimate interest, same as chat tracing | Follows the Langfuse trace retention |
| Question and reply text | personal-adjacent (may hold PII) | Judge input, trace | Service operation | Question is sent redacted (existing `RedactionPolicy`); trace retention as Langfuse |
| Judge critique | derived | Regeneration prompt, trace | Service operation | As the trace |
| Arm, feature, guard tags | non-personal | Evaluation | Service operation | As the trace |
| Card facts (`output.cards`: listing id, title, price, currency, image url) | non-personal (listing data, not personal data) | Grounding evidence for the judges and labellers | Service operation | As the trace; titles pass through `RedactionPolicy` |

The judge receives the already-redacted question, the reply and the grounding facts (listing ids, card titles and prices); no user id.
The exported card facts are listing data, not personal data; they carry no principal id, user id or contact data.

## Threat model

- Assets: buyer-facing reply integrity; the `synthetic` tag (it routes traces to contractors in team-eval, so a forged tag
  could expose real traces); the arm assignment (biases A/B results if forgeable).
- Abuse cases:
  - A client sets `synthetic` through request fields or headers to hide from or leak into labelling queues.
  - A buyer prompt-injects the answer to make the judge pass a wrong price.
  - A slow or failing judge or Flipt degrades or blocks replies.
  - A client picks its own arm.
  - A burst of `flag` checks exhausts memory or the judge model.
- Authz rule: `synthetic` derives only from the forwarded principal, of type `service` and id `service-eval-synth`; no request field and
  no user scope grants it. The eval runner reaches team-ai by direct internal gRPC with the service principal in metadata;
  for any call through the gateway the gateway overwrites client-supplied principal metadata, so an external client cannot
  claim that id. The arm derives only from the
  forwarded principal id, never from a request field. `ShoppingAssistant` scope handling (`ai:use` when
  `AI_USE_SCOPE_REQUIRED`) is unchanged.
- Mitigations: injection resistance is limited to the rule-checkable facts (a price or stock figure absent from the
  grounding is rejected by the existing reply check, independent of the judge); every guard failure path ends in pass or
  safe answer, never an RPC error; bounded pending queue.
