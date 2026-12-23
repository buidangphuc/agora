# LOCK — llm-eval-platform
status: approved
approved-by: Bùi Đăng Phúc (chat, "Duyệt LOCK, build")
date: 2026-12-10
spec: plans/llm-eval-platform/00-spec.md (Locked 2026-11-30)
interfaces: plans/llm-eval-platform/interfaces.md (shared names pinned across slices)

## Slices
| slice | owner | depends_on | rounds | validate | spec_lint | spec-quality | decide (spec) | digest | approve |
|---|---|---|---|---|---|---|---|---|---|
| eval-contract | platform-core | [] | 3 | pass | pass (0 warn) | pass | ENGINE_DOWN (LLM fallback) | 5f609fc008f1 | [x] |
| eval-labeler-role | team-identity | [eval-contract] | 3 | pass | pass (0 warn) | pass | ENGINE_DOWN (LLM fallback) | ea9e1f50fa0d | [x] |
| eval-labeling-service | team-eval (new) | [eval-contract] | 3 + clarify + doc clarify 2026-12-11 (eval_judge_scores row, ES-03 test name; human-approved) | pass | pass (8 PERM warn, internal workers) | pass | ENGINE_DOWN (LLM fallback) | dedec3c792d2 | [x] |
| eval-gateway-routes | team-gateway | [eval-contract, eval-labeling-service, eval-labeler-role] | 2 + clarify (2026-12-10, CreateLabeler route, re-approved by human) | pass | pass (0 warn) | pass | ENGINE_DOWN (LLM fallback) | 0e73cc8bff74 | [x] |
| eval-binary-judges | platform-langfuse | [] | 2 | pass (archive INFO, see below) | pass (9 singular warn) | pass | ENGINE_DOWN (LLM fallback) | 2070c9226695 | [x] |
| eval-inline-guard | team-ai | [eval-binary-judges] | 2 | pass | pass (3 PERM warn, no authz surface) | pass | ENGINE_DOWN (LLM fallback) | 913d3fcbf8a6 | [x] |
| eval-l1-synthetic | team-ai | [eval-inline-guard, eval-labeling-service] | 3 | pass | pass (0 warn) | pass | ENGINE_DOWN (LLM fallback) | cc8a54d925c4 | [x] |
| eval-admin-labeling-ui | team-frontend-admin | [eval-gateway-routes, eval-labeler-role] | 3 | pass | pass (0 warn) | pass | ENGINE_DOWN (LLM fallback) | 129ed776ee8a | [x] |
| eval-buyer-feedback | team-frontend | [eval-gateway-routes] | 2 | pass | pass (0 warn) | pass | ENGINE_DOWN (LLM fallback) | af85286438b5 | [x] |
| eval-dashboards | platform-core | [eval-labeling-service, eval-inline-guard] | 3 | pass | pass (0 warn) | pass | ENGINE_DOWN (LLM fallback) | 41fa36f70270 | [x] |

decide.py could not run (kev engine down / no units); the spec-quality-reviewer ISO 29148 / EARS checklist is the verdict.

## Build order (cross_change_check)
1. eval-contract (sequential, first)  2. eval-binary-judges  3. eval-inline-guard  4. eval-labeler-role  5. eval-labeling-service
6. eval-dashboards  7. eval-gateway-routes  8. eval-admin-labeling-ui  9. eval-buyer-feedback  10. eval-l1-synthetic
Hot-file pairs that must not run in parallel:
- eval-inline-guard ↔ eval-l1-synthetic (team-ai assistant module, `team-ai/app/bootstrap/services.py`)
- eval-labeling-service ↔ eval-gateway-routes (`docker-compose.services.yaml`)
- eval-labeling-service ↔ eval-dashboards (`platform-core/infra/docker-compose.yaml`: eval_ro password / Grafana datasource)

## Cross-change check
pass (round 1 ownership duplicate between eval-contract and eval-labeler-role fixed in round 2)

## Open issues / NEEDS_HUMAN
- Rebase: this branch sits on PR #133 (add-langfuse-llm-observability). eval-binary-judges MODIFIES capability
  `llm-judge-evaluation`, which only exists after #133 is archived: archive #133 first, then this initiative.
- Converge-only e2e: the assistant-path scenarios of eval-binary-judges (assistant_trace_judged, judge_verdict_steered,
  untagged_trace_not_judged, judge_failure_isolated) go green only after eval-inline-guard adds ShoppingAssistant tracing.
- Langfuse 4.88 unknowns verified in build (task 1.1 of eval-binary-judges): CATEGORICAL evaluator output and PATCH of dataType
  (BOOLEAN fallback documented).
- DPO (deploy-time, not blocking local): prod retention of real-trace labels and critiques (`EVAL_REAL_LABEL_RETENTION_DAYS`,
  local default 90); lawful basis for labeller reliability scores; analytics-consent basis for buyer thumbs and behaviour labels.
- Routed risk: auth (labeler role, CreateLabeler, forced password change, eval scopes, service principals), pii (real traces to
  moderators, snapshot of HMAC user ids and question hashes, buyer feedback, consent sweep), proto (eval.v1, identity additions).
- Human decisions locked in (2026-11-30): ShoppingAssistant only; team-eval (Go, eval_db); binary judges; guard hold|flag per
  feature, 800 ms p95, regenerate once then safe answer; labeler via CreateLabeler with one-time password, no in-app terms;
  contractors see synthetic traces only; three labelling modes; reliability 0.8 / 0.8 / 0.4; snapshot every assistant trace;
  gold = hand-written + consensus (no admin promotion); consent withdrawal deletes covert labels; A/B on consented events only,
  winner by business metrics with error/latency/cost guardrails; NextTask serves the oldest batch first; Grafana overview.
- Planner calls (review before signing): consent withdrawal via a daily GetUserConsent sweep (no new identity event);
  service principals via existing metadata pattern (no tokens); synthetic tag requires principal type service AND id
  service-eval-synth; repeat-question rule via snapshot `question_hash` + same HMAC user within 30 min (analytics export has no
  question text); gold lines carry a criterion and the runner writes `gold_criterion`; eval-l1-synthetic owns the hand-written
  gold set; default Vietnamese safe answers in interfaces.md.
- 2026-12-12 eval-dashboards digest cecf50e0e024 -> eb68209b0031: breach shown as red points (human decision 2026-12-12) plus task ticks.
- 2026-12-13 eval-labeler-role digest 30c899fe7883 -> 0bbc7bc50f91: gateway spoof scenario accepts HTTP 404 or UNIMPLEMENTED, duplicate anonymous scenario renamed, VERIFIED BY link (human decision 2026-12-13)
- 2026-12-13 eval-gateway-routes digest 11a6b2bdb548 -> b966818bde69: tasks.md 2.2/2.2b/2.3 capability and scenario references (human decision 2026-12-13)
- 2026-12-13 eval-binary-judges digest 32175f2bbc10 -> ffb1f27e23bd: untagged trace seeded through the Langfuse ingestion API, VERIFIED BY e2e scenario names (human decision 2026-12-13)
- 2026-12-13 eval-inline-guard digest ef411b9e98f0 -> 4f71970e1503: a direct call without a principal is refused UNAUTHENTICATED with no trace, VERIFIED BY for three config scenarios (human decision 2026-12-13)
- 2026-12-13 eval-l1-synthetic digest 5b921c29b314 -> 817d4970fe86: VERIFIED BY e2e scenario names (human decision 2026-12-13)
- 2026-12-13 eval-admin-labeling-ui digest 0018dceed063 -> 0daa99683d00: VERIFIED BY e2e scenario names (human decision 2026-12-13)
- 2026-12-13 eval-buyer-feedback digest c86f81fca3be -> bc9bf5a81c81: VERIFIED BY e2e scenario names (human decision 2026-12-13)
- 2026-12-13 eval-dashboards digest eb68209b0031 -> 41fa36f70270: public.labels renamed to public.eval_labels, VERIFIED BY for internal scenarios (human decision 2026-12-13)
- 2026-12-14 eval-labeling-service digest 34a6a11186b9 -> 693720d23b74: tasks.md ticks only (human approved 2026-12-14).
- 2026-12-15 spec cleanup (human-approved): stale VERIFIED BY paths fixed (eval-labeling-service EB-11/EB-20/EB-22/EB-23/EO-18, eval-gateway-routes other-routes and env-example, eval-l1-synthetic L1-GEN-5, eval-admin-labeling-ui failing review list); done tasks ticked (eval-contract, eval-labeler-role, eval-binary-judges 1.1-2.2, eval-labeling-service 1.5/1.16); privacy declarations in eval-labeling-service and eval-binary-judges name the regex redaction (email, card, phone, secret, national ID; names and addresses not masked). Digests: eval-admin-labeling-ui 0daa99683d00 -> 129ed776ee8a; eval-binary-judges ffb1f27e23bd -> 39d7efaeed32; eval-contract c42d49a7191f -> 5f609fc008f1; eval-gateway-routes b966818bde69 -> 0e73cc8bff74; eval-l1-synthetic 817d4970fe86 -> ba71c160cd10; eval-labeler-role 0bbc7bc50f91 -> ea9e1f50fa0d; eval-labeling-service 693720d23b74 -> 9c8facdfa068
- 2026-12-16 eval-binary-judges digest 39d7efaeed32 -> 2070c9226695: language judge follows the shopper's language, groundedness judge reads the card facts in the output (human decision 2026-12-15)
- 2026-12-16 eval-inline-guard digest 4f71970e1503 -> 715b5f3a5ddf: trace output carries redacted card facts (listing data only); metadata.context and stock left open for the human (human decision 2026-12-15)
- 2026-12-16 eval-labeling-service digest 9c8facdfa068 -> cc932b98123c: agreement view uses the API's weighted consensus (EO-27..EO-29); early buyer vote kept pending until the snapshot arrives, ER-12/ER-34/ER-38 rewritten, ER-39..ER-42 added (human decision 2026-12-15)
- 2026-12-16 eval-buyer-feedback digest bc9bf5a81c81 -> cf0b106bcd47: an early vote is kept (human decision 2026-12-15)
- 2026-12-16 eval-inline-guard digest 715b5f3a5ddf -> 913d3fcbf8a6: metadata.context dropped and stock left out of the cards (human decision 2026-12-16); card-facts scenario VERIFIED BY the assistant_guard e2e
- 2026-12-16 eval-labeling-service digest cc932b98123c -> de88dd501d64: metadata.context dropped, EL-11 (a trace without metadata.context is batched from its cards) added (human decision 2026-12-16); EO-27 VERIFIED BY the judge_agreement e2e
- 2026-12-16 eval-buyer-feedback digest cf0b106bcd47 -> af85286438b5: early-vote scenario VERIFIED BY the buyer_ai_surfaces e2e (live run 2026-12-16)
- 2026-12-16 Copilot review fix round on PR #134 (human-requested): eval-labeling-service digest de88dd501d64 -> 2b7841d34b94
  (ER-43, ER-44 atomic pending-vote resolve and newest-vote-wins; EO-31, EO-32 erased-buyer HMAC tombstone honoured by the
  snapshot poller and review selector; ER-45, EO-30 review retention cutoff and orphan review-item expiry; data classification
  rows for the tombstone and review item trace time/HMAC user id), eval-l1-synthetic digest ba71c160cd10 -> cc8a54d925c4
  (EXP-7 `gold_criterion`, EXP-12 gold line without a known criterion fails step `gold`).
- 2026-12-23 eval-labeling-service digest 2b7841d34b94 -> dedec3c792d2: EO-14 parks a malformed erasure event on
  `identity.events.team-eval.dlq` instead of skipping it (ff1b235bc); VERIFIED BY lines in 5 spec files moved to other tests
  (47bd3ec4d); design.md notes that migrations 0001-0014 are folded into one file (d8c2d7ee7); 42 VERIFIED BY lines name the
  test with its real suffix (human approved all four 2026-12-23)
