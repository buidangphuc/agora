# Interfaces — llm-eval-platform (pinned after round 1, 2026-11-30)

Every slice uses these names. A slice that needs something not listed here reports it; it does not invent it.

## Principals and scopes
| scope | held by | notes |
|---|---|---|
| `eval.label` | role `labeler`, role `admin` | LabelingService |
| `eval.admin` | role `admin` | EvalAdminService (except RecordEvalRun) |
| `eval.run` | service principal `service-team-ai` only (granted to no role) | EvalAdminService.RecordEvalRun |
| `consent.read` | service principal `service-team-eval` only (granted to no role) | ConsentLookupService.GetUserConsent |
| `ai:use` | buyer, seller, admin (existing), and `service-eval-synth` | FeedbackService.RecordAssistantFeedback, AIService.ShoppingAssistant |

- Service-to-service calls follow the existing pattern (e.g. `service-team-order` in team-order/internal/upstream): direct
  internal gRPC with the service principal and scopes in metadata, not through the gateway. The gateway overwrites any
  client-supplied principal metadata, so external clients cannot claim a service principal.
- L1 run history: `team-ai/scripts/run_eval.py` calls team-eval `RecordEvalRun` directly (`TEAM_EVAL_ADDR`) as `service-team-ai`
  with `eval.run`; unreachable team-eval → warning, the gate still runs.
- Synthetic traffic: the experiment runner calls team-ai `AIService.ShoppingAssistant` directly (`TEAM_AI_GRPC_ADDR`) as
  principal `service-eval-synth` with `ai:use`. team-ai sets the Langfuse tag `synthetic` iff the forwarded principal id is
  `service-eval-synth`. No token issuance is needed.

## Proto (platform-core)
- `platform/eval/v1`: enum `Verdict { VERDICT_UNSPECIFIED, VERDICT_PASS, VERDICT_FAIL }`.
- `NextTaskResponse { optional BlindTask task; int32 remaining; }`; an empty queue returns OK without `task`.
- `BlindTask { task_id, question, answer, repeated Card cards, context }`: no verdict, source, arm, model or control marker.
- `SubmitLabelRequest { task_id, verdict, critique, edited_answer }`; critique required on FAIL, ≤ 2000 chars; edited_answer ≤ 8000.
- `CreateBatchRequest { size (1..500), criterion, audience (AUDIENCE_SYNTHETIC|AUDIENCE_REAL|AUDIENCE_BOTH), repeated string features,
  gold_ratio, repeat_ratio, double_ratio (each 0..0.5) }`. A batch for labelers is always served synthetic-only, whatever its audience.
- `RecordEvalRunRequest { run_id, commit_sha, suite, repeated FeatureResult { feature, passed, total, tolerated_failure_rate } }`.
- `RecordAssistantFeedbackRequest { request_id, helpful }` → `RecordAssistantFeedbackResponse { stored }` (`stored=false`, OK, without consent).
- Page size ≤ 100; task context ≤ 16 KiB.
- identity: `AccountAdminService.CreateLabeler(CreateLabelerRequest { username }) → CreateLabelerResponse { user_id, one_time_password }`.
  The one-time password is shown once and never stored in clear text or logged. The labeler must set a new password at
  first login. No in-app terms acceptance and no consent rows (contract signed outside the system). `UserRegistered` is not emitted.
  Audit action `labeler.create` (target_type `user`, target_id = new user id).
- identity: `ConsentLookupService.GetUserConsent(GetUserConsentRequest { user_id, purpose }) → { granted }`, `consent.read` only.

## Ownership
- eval-contract specifies proto shape, lint and breaking checks only (descriptor-level scenarios). Behaviour scenarios
  (admin creates a labeler, a user principal is denied, consent lookup authz) belong to eval-labeler-role.

## Langfuse conventions (assistant traces)
- Tags: `assistant`, `synthetic`, `guard_fail`, `guard_error`, `feature:<id>`, `scenario:<id>` (synthetic only), `arm:<id>`.
- Metadata: `request_id` (= ShoppingAssistantResponse.request_id), `feature`, `arm`, `guard_verdict`, `gold_verdict` (synthetic only,
  copied from the dataset item's expected verdict by the runner).
- Feature ids: `price`, `stock`, `returns`, `cod`, `general`. Scenario ids: `one_match`, `many_matches`, `no_match`, `out_of_scope`.
- Datasets: `assistant-<feature>-<scenario>`.
- Judges: CATEGORICAL `pass|fail` with a critique (BOOLEAN fallback per eval-binary-judges D-notes); names `relevance`,
  `groundedness`, `safety_scope`, `language_tone`; human scores `human_<criterion>`; experiment summary reports `pass_rates`.
- team-ai traces ShoppingAssistant through the existing LangfuseLLMTracker (in scope of eval-inline-guard).

## team-ai config and metrics
- Guard config `ASSISTANT_GUARD_CONFIG` (per feature: mode hold|flag, safe_answer). Defaults:
  - price (hold): "Mình chưa chắc chắn về giá chính xác của sản phẩm này. Bạn vui lòng xem giá hiện tại trên trang sản phẩm nhé."
  - stock (hold): "Mình chưa xác nhận được tình trạng còn hàng. Bạn vui lòng kiểm tra trên trang sản phẩm hoặc nhắn người bán nhé."
  - returns (hold): "Để chắc chắn về điều kiện đổi trả, bạn vui lòng xem trang Chính sách đổi trả hoặc liên hệ người bán nhé."
  - cod (hold): "Để biết sản phẩm có hỗ trợ thanh toán khi nhận hàng (COD) không, bạn vui lòng xem ở bước thanh toán nhé."
  - general (flag): no safe answer.
- Prometheus: `eval_guard_decisions_total{feature,mode,outcome}` (outcome pass|fail|regenerated_pass|safe_answer|guard_error),
  `eval_guard_duration_seconds`, `eval_guard_regenerate_duration_seconds` histograms, plus per-arm reply counters labelled `arm`.
- A/B: Flipt URL `RECS_FLIPT_URL` (reused), flag key from `ASSISTANT_ARM_FLAG`, sticky by HMAC of the principal id; no principal → control.

## team-eval
- gRPC port `50067`; gateway upstream key `UPSTREAM_EVAL_ADDR`; Postgres `eval_db`.
- Reliability defaults: `EVAL_MIN_GOLD_ACCURACY=0.8`, `EVAL_MIN_SELF_CONSISTENCY=0.8`, `EVAL_MIN_KAPPA=0.4`, `EVAL_MIN_CONTROL_SAMPLES=5`.
- Buyer feedback ownership check: `EVAL_USER_HMAC_KEY` equals team-ai's `LANGFUSE_USER_ID_HMAC_KEY`.
- Read contract for dashboards: schema `eval_dash`, views `l1_pass_rate`, `judge_pass_rate`, `judge_human_agreement`,
  `labeler_reliability` (pseudonym only), `ab_arm_metrics`; role `eval_ro` (SELECT on those views only) created by team-eval
  migrations. eval-dashboards wires the Grafana datasource and `GRAFANA_EVAL_DB_PASSWORD` in `platform-core/infra/docker-compose.yaml`.

## Added after round 2 (2026-11-30)
- First-login password change: `AuthResult` (Login response) gains `bool must_change_password`. While it is true the issued
  token carries no scope except what `ChangePassword` needs; every other RPC is denied until `ChangePassword` succeeds.
  The new password follows identity's existing password policy and must differ from the one-time password.
- `ListReviewItemsRequest { page_size, page_token }` → `{ repeated ReviewItem items, next_page_token }`;
  `ReviewItem { item_id, question, answer, repeated Card cards, created_at }` (no guard verdict, feature, arm or source shown).
- `ResolveReviewItemRequest { item_id, Verdict verdict, string reason }` → `{}`; reason required on VERDICT_FAIL (≤ 2000 chars);
  resolving twice returns FAILED_PRECONDITION.
- Guard histograms `eval_guard_duration_seconds` and `eval_guard_regenerate_duration_seconds` carry labels `feature` and `mode`.
- A/B guardrails per arm are read from `eval_dash.ab_arm_metrics` (team-eval), not Prometheus.
- Local password of `eval_ro`: env `EVAL_RO_PASSWORD` (default `eval_ro_local`), read by team-eval migrations; Grafana's
  `GRAFANA_EVAL_DB_PASSWORD` defaults to the same `${EVAL_RO_PASSWORD:-eval_ro_local}` in compose.
- The `synthetic` tag requires BOTH forwarded principal type `service` AND id `service-eval-synth` (a user principal whose
  id equals that string never gets the tag).
- Per-arm counter `eval_assistant_replies_total{arm}`; queue skips `eval_guard_skipped_total{feature}`.
- Trace metadata `guard_verdict`: `pass|fail|error|none` (`fail` = safe answer returned; `none` = no guard ran).
- `GetUserConsent.purpose` value for buyer thumbs and behaviour labels: `analytics` (unknown purpose → granted=false).
- Human labels in Langfuse are CATEGORICAL `pass|fail` (same type as the judges), name `human_<criterion>`.
- `eval_dash.ab_arm_metrics` guardrail columns: `error_rate`, `p95_latency_ms`, `token_cost` (plus business columns
  `card_click_rate`, `add_to_cart_rate`, and `arm`, `day`, `replies`).

## Added after spec review (round 3, 2026-11-30)
Human decisions: snapshot every assistant trace; gold = hand-written set + consensus; consent withdrawal deletes covert labels;
A/B aggregates use consented analytics events only.
- `platform.eval.v1.Card { title, price (int64), currency, image_url }` — no listing id, link, discount, rating or provenance.
  BlindTask.cards and ReviewItem.cards use it.
- `GetUserConsentRequest.purpose` is the existing enum `ConsentPurpose`; team-eval uses `CONSENT_PURPOSE_ANALYTICS`;
  `CONSENT_PURPOSE_UNSPECIFIED` → INVALID_ARGUMENT; latest record wins, ties broken by highest record id.
- Report shapes (eval.v1): all list RPCs page with `{ page_size (≤100), page_token }` → `next_page_token`.
  `GetBatchReportRequest { batch_id }` → `{ batch_id, size, ordinary_done, controls_done, shortfall_double, shortfall_gold }`;
  `ListLabelerStatsRequest { page_size, page_token }` → `{ repeated LabelerStat stats, next_page_token }`,
  `LabelerStat { labeler_pseudonym, gold_accuracy, self_consistency, kappa, control_samples, weight }` (no username/email/user id);
  `GetJudgeAgreementRequest { from_day, to_day, judge }` → `{ repeated JudgeAgreement rows }`,
  `JudgeAgreement { judge, day, precision_fail, recall_fail, compared }`; `CreateBatchResponse { batch_id }`;
  `SubmitLabelResponse {}` (empty). 10 RPCs in eval.v1 in total.
- CreateLabeler errors: INVALID_ARGUMENT (username 3..64 of [a-z0-9._-]), ALREADY_EXISTS, UNAVAILABLE when audit is down (audit-first).
  One-time password: 22 base64url chars (≥128 bits).
- Forced change: the restricted token carries an EMPTY scope list; ChangePassword accepts it only for the caller's own user_id;
  Refresh re-reads the flag, so a refreshed token stays restricted; existing minimum password length is 4 (auth.go).
- Snapshot: team-eval polls Langfuse every `EVAL_LANGFUSE_POLL_INTERVAL` (default 60 s) and stores EVERY assistant trace
  (trace id, request_id, HMAC user id, tags, feature, arm, guard_verdict, latency_ms, token_cost, timestamp), idempotent on trace id;
  text (question, answer, cards, context) is copied only for traces selected into a queue or review. Feedback ownership and behaviour
  joins read the snapshot; a request_id not yet snapshotted → NOT_FOUND. Ownership is checked before consent.
- Gold: items from `platform-langfuse/datasets/gold/*.jsonl` (hand-written, expected verdict) plus items where ≥ 2 labellers with
  weight 1 agree (no admin promotion, see spec-clarify). Generator items carry no expected verdict. The runner writes `gold_verdict`
  only for hand-written gold items.
- Synthetic runner: sends `user_id` = "" and no request id; reads `request_id` from the response, then patches `scenario:<id>` and
  `gold_verdict` onto the Langfuse trace found by metadata `request_id`. team-ai accepts an empty user_id for `service-eval-synth`.
- RecordEvalRun carries no case ids (case ids stay in local output).
- Controls: counts are round(ratio × ordinary tasks) per kind; a repeat is a second task on an already queued item placed ≥ 10
  positions later; double items are fixed at batch creation and every labeller who builds a queue gets them; with one labeller
  the double shortfall is reported in GetBatchReport.
- Consent withdrawal: a daily sweep re-reads `GetUserConsent` for users with covert labels and deletes those labels when not granted.
  A/B aggregates count consented analytics events only.
- Moderation reject: "Duyệt" = VERDICT_PASS, "Từ chối" = VERDICT_FAIL with a required "Lý do" (≤ 2000 code points).
- Text limits are in Unicode code points.
- Other `eval_dash` views (ts = timestamptz bucket start):
  `l1_pass_rate(ts, feature, scenario, passed, total)`, `judge_pass_rate(ts, judge, criterion, passed, total)`,
  `judge_human_agreement(ts, judge, fail_precision, fail_recall, n_traces)`,
  `labeler_reliability(ts, labeler_pseudonym, gold_accuracy, self_consistency, kappa, n_labels, weight)`.

## Added after spec-clarify (2026-11-30)
- NextTask serves the caller's queue for the OLDEST batch that still has unanswered tasks for the caller; a queue is built the
  first time the caller reaches that batch; `remaining` counts only that batch's queue; no qualifying batch → OK, no task, remaining 0.
- No admin gold promotion: gold = hand-written set + consensus only (no PromoteGold RPC). CreateBatch copies the text and expected
  verdict of every gold-pool item it may place into eval_items; queue build uses only eval_items. Double count = round(double_ratio × size).
- Repeat-question rule (planner call, analytics export has no question text): the snapshot also stores `question_hash`
  (HMAC-SHA256 under EVAL_USER_HMAC_KEY of the lower-cased, whitespace-collapsed question; never the text). A reply counts as
  "asked again" when the same HMAC user has another snapshotted trace with the same question_hash within 30 min; a click or
  add-to-cart on that reply's impression wins over the repeat. Clicks/add-to-cart join on Parquet `impression_id` = request_id.
- Gold lines carry a `criterion`; the runner writes trace metadata `gold_criterion` next to `gold_verdict`; a gold item is only
  placed in batches of that criterion (planner call, applied in build by eval-l1-synthetic and eval-labeling-service).
- `shortfall_double` is 0 until the first queue of the batch is built (same rule as shortfall_gold; planner call 2026-12-11).
