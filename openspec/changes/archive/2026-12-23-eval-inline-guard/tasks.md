## 1. Code track (team-ai)

- [x] 1.1 Settings `ASSISTANT_GUARD_ENABLED`, `ASSISTANT_GUARD_CONFIG` (validated JSON, defaults), `ASSISTANT_GUARD_TIMEOUT_MS`,
  `ASSISTANT_GUARD_MAX_PENDING`, `ASSISTANT_ARM_FLAG`, `ASSISTANT_ARM_TIMEOUT_MS`; fail-fast validation. Scenarios: guard
  config invalid mode, hold without safe answer, guard disabled.
- [x] 1.2 Rule classifier over message + grounding (`business/ai_assistant`), feature tag. Scenarios: price, COD wins over
  price, general without match, grounding failure.
- [x] 1.3 Guard module: judge call via `ModelRouter.chat_model("judge")`, strict verdict parse, timeout, hold flow
  (regenerate once with critique, safe answer, `guard_fail`, `guard_error`), judge input without user id. Scenarios: all
  hold-feature scenarios.
- [x] 1.4 Flag flow: background check with bounded pending set, `skipped` counter, metrics `eval_guard_decisions_total`,
  `eval_guard_duration_seconds`, `eval_guard_regenerate_duration_seconds`, `eval_guard_skipped_total`,
  `eval_assistant_replies_total`. Scenarios: metrics requirement. Scenarios: flag does not wait, flag failure tags only, pending bounded.
- [x] 1.5 Arm assigner reusing the Flipt client pattern of `FliptExperimentAssigner` (HMAC entity id, attachment parser with
  range checks); apply overrides to prompt version, model target, guard config, retrieval; trace metadata `arm*`.
  Scenarios: sticky arm, split, Flipt down, client cannot choose, each override, out-of-range attachment, no attachment.
- [x] 1.2b Servicer passes the forwarded principal (type, id) into `ShoppingAssistantService.answer`; `synthetic` tag iff the principal type is `service` and
  the id is `service-eval-synth`. Scenarios: synthetic principal, buyer cannot forge, buyer principal never synthetic, user principal named like the service, missing principal.
- [x] 1.6 Trace the unary assistant call with `LangfuseLLMTracker` (tags `assistant`, `feature:<id>`, `arm:<id>`, `guard_fail`, `guard_error`, `synthetic`;
  metadata `request_id`, `feature`, `arm`, `guard_verdict`); default safe answers as pinned in `interfaces.md`.
  Scenarios: traced-call requirement, default safe answers; export failure never fails the RPC. reply key joins trace, tracing failure.
- [x] 1.7 Unit tests per scenario above, a latency check for the flag path, and a `scopes.py`/descriptor test showing the RPC
  gate is unchanged. Add the capability to `team-ai/FEATURES.yaml` is done by the e2e author, not here.
- [x] 1.8 Export the card facts used for grounding as trace output `{answer, cards}` (listing id, redacted title, price, currency,
  image url) on the direct and deferred flag exports; the judge facts name each card's listing id (human-approved 2026-12-15).
  Verify: `tests/unit/modules/ai_assistant/test_assistant_trace_card_facts.py`. Scenarios: The trace output carries the card
  facts, The deferred flag export carries the card facts, Exported card facts hold listing data only, Card titles pass through
  the redaction policy, A reply without cards exports an empty card list, The judge input names the card facts.
  Decided 2026-12-16 (human): `metadata.context` is not exported (dropped; facts are read from `output.cards`) and stock is
  not part of the cards.

## 2. E2E track (platform-e2e, run in a feature env via `agora_env.py`)

- [x] 2.1 Feature `assistant_guard`: hold pass, regenerate-then-pass, two-fail safe answer + `guard_fail`, timeout +
  `guard_error`, malformed verdict, judge never sees user id (llm-fake scripted verdicts; Langfuse fake ingestion or real
  Langfuse profile to read tags). Scenarios: all hold-feature scenarios.
- [x] 2.2 Feature `assistant_guard` flag mode: reply not delayed by a slow judge, fail tags only, pending bound. Scenarios: flag
  requirements. 2026-12-23, owner decision: the p95 budget of 50 ms over guard off (200 + 200 requests) is dropped;
  `test_service_flag_reply_is_unguarded_reply_while_judge_hangs` keeps the proof that a reply does not wait for the judge.
- [x] 2.3 Feature `assistant_arms`: seed a Flipt flag with variants and attachments; sticky arm, split, Flipt down, client
  header cannot choose arm, each override, out-of-range attachment. Scenarios: arm requirements.
- [x] 2.4 Feature `assistant_synthetic_tag`: call team-ai directly (internal gRPC) as `service-eval-synth` and as a buyer through
  the gateway with a forged header; assert tag presence/absence by `request_id`. Scenarios: synthetic requirement.
- [x] 2.5 Classification e2e rows for price, COD, general and grounding failure. Scenarios: classification requirement.
- [x] 2.6 Feature `assistant_metrics`: scrape team-ai `/metrics` after scripted hold/flag/arm calls and assert the pinned
  counters and histograms. Scenarios: metrics requirement, traced-call requirement.
