## Context

team-eval is new. Layout, config loading, store/migrate pattern and health come from go-sdk v1 as used by
`audit`. The `eval.v1` proto does not exist in `platform-core/packages/proto` yet (slice `eval-contract`); this
slice implements it unchanged.

## Decisions

- Snapshot, not live read: the poller stores metadata of every assistant trace in `eval_trace_snapshots` and refreshes `eval_judge_scores`; batch build and review selection copy text into
  `eval_items` (question, answer, cards, context) for selected traces only. The
  NextTask path touches Postgres only. Judge verdicts stay in a separate table `eval_judge_scores`, joined only by
  admin reports; the task view query selects explicit columns and cannot reach them.
- Opaque tasks: `eval_tasks(task_id uuid, labeller, item_id, position, kind)`; `kind` in
  {ordinary, gold, repeat, double} is never returned. A repeat is a new task row on the same item with a new id, placed
  at least 10 positions after the original. A double-assigned item appears in two labellers' queues.
- Audience filter: `eval_items.synthetic bool`. Queue build and task lookup use `WHERE synthetic` when the caller
  holds `eval.label` and lacks `eval.admin`. A real item is never inserted into a labeler's queue, and the lookup
  repeats the filter (defence in depth).
- Weights: label weight = 1 or 0, computed from current reliability at read time (not stored on the label), so a
  recovered labeller regains weight without rewriting rows. Below `EVAL_MIN_CONTROL_SAMPLES` control answers a
  labeller is provisional with weight 1; the report flags it.
- Consensus per item for judge agreement: sum of weights of `fail` labels > half of the total weight; items with total
  weight 0 are excluded. Consensus uses `batch` and `moderator_review` labels only; covert weak labels (buyer thumbs, behaviour) never count;
  moderator review labels count as weight 1.
- Write-back (batch labels only): `eval_writebacks` rows drained by a worker, POST `/api/public/scores` with name `human_<criterion>`, CATEGORICAL string `pass|fail`, metadata `labeller` = pseudonym,
  deterministic score id (`<item>-<label>`), the comment carries the critique for synthetic traces only; for real traces the
  comment is empty, so real text lives only in eval_db, which has the retention sweep.
- Langfuse tags used (pinned in interfaces.md): `assistant`, `synthetic`, `guard_fail`, `guard_error`, `feature:<id>`,
  `scenario:<id>`, `arm:<id>`; gold verdict in trace metadata `gold_verdict` copied by the experiment runner from the dataset item's expected verdict (honoured on synthetic traces only).
- Consent: team-eval calls `ConsentLookupService.GetUserConsent(user_id, purpose=analytics)` as `service-team-eval` (`consent.read`) for each buyer write and each behaviour row's user;
  identity failure fails closed.
- Port 50067, DB `eval_db`, role `eval_svc`. Dashboards read schema `eval_dash` (views `l1_pass_rate`, `judge_pass_rate`,
  `judge_human_agreement`, `labeler_reliability`, `ab_arm_metrics`) as role `eval_ro`, created by the migrations with
  password from `EVAL_RO_PASSWORD`. Arm guardrails (error rate, p95 latency, token cost) are computed from snapshotted traces.
- A labeler batch is always synthetic-only whatever its audience; `RecordEvalRun` needs `eval.run`, not `eval.admin`.

## Risks

- Proto shapes follow plans/llm-eval-platform/interfaces.md; eval-contract must match it.
- Covert rows keep the identity user id so the daily consent sweep can call `GetUserConsent`; the sweep keeps rows when identity is down.
- Doubles are extra items drawn at batch creation and appended to every labeller's queue; shortfall_double counts doubles present in fewer than two queues.
- Gold is hand-written + consensus only; `CreateBatch` copies gold-pool text and `gold_verdict` into `eval_items`, and queue build reads only `eval_items`.
- NextTask serves the caller's queue for the oldest batch with unanswered tasks for the caller; the queue is built on first reach; `remaining` counts that batch only.
- Synthetic `guard_fail` traces are excluded from review items (the review selector skips traces tagged `synthetic`).
- Judge verdicts for agreement are recomputed on each snapshot poll (agreement refresh); agreement reads the last refreshed `eval_judge_scores`.
- Double count = round(double_ratio x size); a real-only batch has no synthetic pool and so no doubles.
- Repeat-question rule: the Parquet export has session_id, principal_id and impression_id but no question text, so the snapshot stores `question_hash` (HMAC of the normalised question) and a reply counts as asked again when the same HMAC user has another snapshotted trace with the same hash within 30 min; a click or add-to-cart wins.
- Sampling: the size remainder is distributed one item at a time across randomly chosen strata; AUDIENCE_BOTH takes its quota over the union of synthetic and real strata.
- `shortfall_gold` is 0 until a queue is built; the hand-written `gold_verdict` applies to the batch's criterion (one verdict per gold line).

## Clarifications

- 2026-12-15 (human, Copilot review on team-ai `shopping.py`): team-ai exports the card facts used for grounding as trace
  output `{answer, cards}`, each card `{listing_id, title, price, currency, image_url}`; the snapshot reads `output.answer`
  and `output.cards` unchanged. Card facts are listing data, not personal data (data classification row split from the text
  copy).
- 2026-12-16 (human): `metadata.context` is dropped: team-ai does not export it, and team-eval and the judges read the grounding
  facts from `output.cards`. A trace without `metadata.context` is snapshotted and batched with an empty `context` (the
  `BlindTask.context` field stays in the contract and is empty for assistant traces) (EL-11).
- 2026-12-23 (track D): the team-eval migrations `0001` to `0014` named in this change are folded into one file,
  `contexts/ai/eval/internal/store/migrations/0001_init.{up,down}.sql`, with the same schema, grants and roles.
- 2026-12-15 (human, Copilot review on `0002_eval_schema.up.sql`): `eval_dash.judge_human_agreement` is recreated by a new
  migration (`0011`, 0002 untouched) on the same eligible, reliability-weighted consensus per trace and criterion as
  `GetJudgeAgreement`, bucketed by UTC trace day like the API; column names, types and the `eval_ro` grant are unchanged.
  The weights come from `eval_labeler_weights` (labeller id, weight), rebuilt with `eval_labeler_stats` on each snapshot
  poll, so the view lags the API's read-time weights by at most `EVAL_LANGFUSE_POLL_INTERVAL`; UserErased re-keys its rows.
- 2026-12-15 (human, Copilot review on team-frontend `actions.ts`): an early buyer vote (request_id with no snapshot yet) is
  stored pending, keyed by (request_id, caller) with the caller's user id and HMAC, after the consent check as today, and
  answered `stored: true` (response shape unchanged). Pending votes are resolved every `EVAL_LANGFUSE_POLL_INTERVAL` and right
  after a vote is stored: attached as a `buyer_thumb` label when the snapshot's HMAC user id matches, dropped otherwise, deleted
  after `EVAL_PENDING_FEEDBACK_TTL` (default 24h). A foreign snapshot still answers NOT_FOUND before consent; an unknown
  request_id is no longer NOT_FOUND. UserErased and the consent sweep delete pending votes (the sweep covers them so a
  withdrawn buyer's vote cannot turn into a label). Migration `0012_pending_feedback`.
- 2026-12-16 (Copilot review on PR #134, fixes requested by the human): resolving pending votes is one statement (DELETE ...
  RETURNING feeding the label insert), so a snapshot committed mid-resolve cannot drop a vote unattached; owner-mismatch drops
  and the TTL sweep stay. A resolved vote keeps its pending `created_at` as the label time and only replaces an older stored
  thumb; a direct vote deletes the caller's pending row for that request_id in its own transaction (ER-43, ER-44). UserErased
  stores an HMAC-only tombstone (`eval_erased_users`, migration `0013`, which also adds `eval_review_items.user_hmac`); the
  snapshot poller, its judge refresh and the review selector take a shared per-user advisory lock (`hashtextextended` of the
  HMAC) and check the tombstone in the insert's transaction, the erasure takes it exclusively (EO-31, EO-32). The review
  selector lists Langfuse from the retention cutoff and skips older traces; review items keep `trace_ts` (migration `0014`,
  backfilled from the snapshot, else the copy time) and the sweeper expires review items without a snapshot by it (ER-45,
  EO-30).
