## 1. Code track (tests first, then code)

- [x] 1.1 Scaffold `team-eval` from the team-audit layout: go.mod (go-sdk v1 tag), cmd/server, internal/{app,config,store,rpc}, Dockerfile (non-root), Makefile, buf.gen.yaml consuming `platform/eval/v1` stubs; startup tests (EO-16, EO-17)
- [x] 1.2 Migrations `eval_trace_snapshots`, `eval_batches`, `eval_items`, `eval_judge_scores`, `eval_tasks`, `eval_labels`, `eval_writebacks`, `eval_review_items`, `eval_buyer_feedback`, `eval_behaviour`, `eval_ab_daily`, `eval_l1_runs`, schema `eval_dash` with the five views at the pinned columns, roles `eval_svc` and `eval_ro` (password `EVAL_RO_PASSWORD`) with view-only grants; grants and column tests (EO-07, EO-19..EO-24, EO-26)
- [x] 1.3 Langfuse client (traces read with paging and timeout, scores write and delete) with a fake; snapshot poller with judge score refresh (ES-01..ES-07, incl. `question_hash`)
- [x] 1.4 Sampling and stratification package, `CreateBatch`, `GetBatchReport`, audience filter in the store query (EB-01..EB-06, EB-17, EB-27, EB-28, EB-21, EB-23, EB-24, EL-04, EL-08, EL-10)
- [x] 1.5 Queue builder with shuffle, controls (gold pool: hand-written and consensus only; repeat gap; fixed doubles of round(double_ratio x size); queue build reads only eval_items), shortfall reporting (EC-01..EC-05, EC-17..EC-20, EC-22, EC-24..EC-27)
- [x] 1.6 `NextTask` / `SubmitLabel` with blind projection, opaque ids, authz by scope and role, code-point limits, benchmarks (EB-07, EB-08..EB-11, EB-12..EB-16, EB-18..EB-20, EB-22, EB-25, EB-26, EL-01..EL-07, EL-09)
- [x] 1.7 Reliability package: gold accuracy, self-consistency, Cohen's kappa, thresholds, weight at read time, `ListLabelerStats` with paging (EC-07..EC-16, EC-23)
- [x] 1.8 Agreement package and `GetJudgeAgreement` (UTC trace-timestamp day buckets); write-back worker with CATEGORICAL score, `labeller` metadata, retry, real-trace comment stripping, covert exclusion (EJ-01..EJ-13)
- [x] 1.9 Review selector (seedable sampler), `ListReviewItems`, `ResolveReviewItem` (ER-01..ER-08, ER-23..ER-25)
- [x] 1.10 `RecordAssistantFeedback`: length check, snapshot ownership check before consent, consent via `ConsentLookupService.GetUserConsent` as `service-team-eval`, upsert (ER-09..ER-15, ER-34, ER-35, ER-38)
- [x] 1.11 Consent-withdrawal sweep (ER-27..ER-29)
- [x] 1.12 Parquet pull job: behaviour labels with repeat rule, consented-only aggregates, guardrails, UTC day, idempotency, error survival (ER-16..ER-21, ER-26, ER-30..ER-33, ER-36, ER-37; repeat rule via `question_hash`)
- [x] 1.13 `RecordEvalRun` with scope `eval.run`, Prometheus metrics, no-id metric test (EO-01..EO-06, EO-18, EO-25)
- [x] 1.14 Retention sweeper (incl. snapshot rows) and `UserErased` consumer (EO-08..EO-15)
- [x] 1.15 Compose: `team-eval-migrate` and `team-eval-svc` in `docker-compose.services.yaml` (serialised with eval-gateway-routes); `eval_db` and roles in `platform-core/infra`; README
- [x] 1.16 `team-eval` gate: unit tests, coverage per repo policy, lint (sloglint forbidden keys), `openspec validate eval-labeling-service --strict`
- [x] 1.17 Migration `0011_agreement_weighted_view`: `eval_labeler_weights` refreshed with the labeller stats and re-keyed on
  UserErased; `eval_dash.judge_human_agreement` recreated on the API's weighted consensus (human-approved 2026-12-15)
  (EO-27..EO-29)
- [x] 1.18 Early buyer votes: migration `0012_pending_feedback`, pending store/resolve (attach, owner-mismatch drop, TTL sweep),
  `EVAL_PENDING_FEEDBACK_TTL` (default 24h), consent sweep and UserErased delete pending votes (human-approved 2026-12-15)
  (ER-12, ER-34, ER-38..ER-42)
- [x] 1.19 A trace without `metadata.context` is batched with an empty context and its cards (human decision 2026-12-16,
  `metadata.context` dropped) (EL-11)
- [x] 1.20 Copilot review fixes (2026-12-16): atomic pending-vote resolve and newest-vote-wins (ER-43, ER-44); erased-buyer
  tombstone (migration `0013`) enforced by the snapshot poller and review selector under a per-user lock (EO-31, EO-32);
  review selector retention cutoff and orphan review-item expiry (migration `0014`) (ER-45, EO-30)

## 2. E2E track (platform-e2e, feature env via agora_env.py)

- [x] 2.1 `eval/labeling_batches.feature`, `labeling_submit.feature`, `labeling_blinding.feature` (EB-02..EB-10, EB-12..EB-19, EB-21, EB-25, EL-01..EL-07, EL-09, EL-10); Langfuse seeded with synthetic and real tagged traces through the Langfuse public API
- [x] 2.2 `labeling_controls.feature`, `labeling_reliability.feature` (EC-01, EC-04, EC-05, EC-07, EC-08, EC-11, EC-12, EC-19, EC-23)
- [x] 2.3 `judge_agreement.feature`, `label_writeback.feature` (EJ-01, EJ-04..EJ-09)
- [x] 2.4 `review_items.feature`, `buyer_feedback.feature` (ER-01, ER-03..ER-06, ER-09..ER-15, ER-23..ER-25, ER-34); consent fixture through identity
- [x] 2.5 `consent_sweep.feature` with `EVAL_CONSENT_SWEEP_INTERVAL` shortened (ER-27)
- [x] 2.6 `behaviour_labels.feature` with a seeded Parquet export (ER-16, ER-17, ER-19)
- [x] 2.7 `eval_runs.feature`, `eval_ops.feature` (incl. EO-07, EO-19..EO-24 via eval_ro), `eval_retention.feature`, `eval_erasure.feature` (EO-01..EO-06, EO-08, EO-12, EO-15, EO-16, EO-25)
- [x] 2.8 FEATURES.yaml entries for team-eval (e2e-author) and `features check`
- [x] 2.9 Until `eval-gateway-routes` merges, scenarios call team-eval gRPC directly with minted principals; switch to the gateway afterwards
