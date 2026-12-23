Two tracks run in parallel; write sets are disjoint (code: `team-ai`, `platform-langfuse`; e2e: `platform-e2e`).
Runs after eval-inline-guard and eval-labeling-service (hot file: the team-ai assistant module).

## Code track

- [x] 1.1 Add the generic assertions (`no_raw_ids`, `no_ungrounded_facts`, `language`) as evaluators under
  `team-ai/app/modules/ai/evals/`. Covers L1-GEN-1..5 (assertions incl. stock phrases, 9/12-digit ids, `scenario_outcome`). Verify: `uv run pytest tests/unit/test_l1_assertions.py`.
- [x] 1.2 Add `evals/assistant_l1.jsonl` (>= 3 cases for each of the 20 cells, with `feature`, `scenario`, `lang`, optional
  `stock`, `known_titles` for `no_match`/`out_of_scope`, card prices <= 8 digits) and `evals/assistant_l1_thresholds.json`. Covers L1-GROUP-1, L1-GROUP-3. Verify: `make eval` summary lists 5 x 4 cells.
- [x] 1.3 Extend `scripts/run_eval.py`: metadata validation, per-feature and per-scenario counters, exact decimal thresholds (Fraction), `breached`,
  exit codes 0/1/2, `--suite` default file stem. Keep old suites and `--min-score` unchanged. Covers L1-GROUP-2, L1-GROUP-3, L1-THR-1..4. Verify:
  `uv run pytest tests/unit/test_run_eval_l1.py` and `make eval` on the old files still exits as before.
- [x] 1.4 Add the run-history client (direct gRPC `RecordEvalRun` as `service-team-ai` with scope `eval.run` via principal
  metadata, 3 s total deadline incl. one retry, only pinned fields, `commit_sha` from `COMMIT_SHA`/git/`unknown`, run id, warn-and-continue incl. empty address) and setting `TEAM_EVAL_ADDR` in `.env.example`; wire it into `run_eval`. Needs the generated eval stubs from
  eval-contract. Covers L1-POST-2..5, L1-POST-7. Verify: `uv run pytest tests/unit/test_run_history.py`.
- [x] 1.5 Add `scripts/generate_cases.py` (prompt per cell, model router call, PII filter, stable item ids, Langfuse upsert,
  exit codes). Add the deterministic varied-list directive to `llm-fake` if absent (design: Varied-list directive).
  `--seed` default 0, no expected verdict on items, `langfuse-config` step. Covers GEN-2..7. Verify: `uv run pytest tests/unit/test_generate_cases.py`.
- [x] 1.6 Extend `platform-langfuse` experiment: `assistant-*` datasets, direct gRPC `ShoppingAssistant` call to
  `TEAM_AI_GRPC_ADDR` as `service-eval-synth` with `ai:use`, `user_id` "" and no request id, trace lookup by `request_id`, `scenario:<id>` tag patch, `gold_verdict` patch for `source=gold` items only (gold file upsert), `langfuse-config` check, binary-judge wait and
  `pass_rates`, no buyer registration, dataset name and size checks; leave the `chat-mock` path as is. Covers EXP-2, EXP-3,
  EXP-5, EXP-6, EXP-7, EXP-8, EXP-9, EXP-10, EXP-11. Verify: `uv run pytest tests/test_experiment_assistant.py`.
- [x] 1.7 Update `team-ai/evals/README.md`, `platform-langfuse/README.md`, `team-ai/FEATURES.yaml` is left to the e2e author.
  Verify: `scripts/check_env_example.py` passes.
- [x] 1.8 Gold lines carry `expected_output.criterion`; the runner writes trace metadata `gold_criterion` beside
  `gold_verdict` and fails step `gold` for a line without a known criterion (Copilot review 2026-12-16). Covers EXP-7,
  EXP-12. Verify: `uv run pytest tests/test_experiment_assistant.py`.

## e2e track (platform-e2e)

- [x] 2.1 Feature `eval_l1`: scenario `l1_run_recorded` (L1-POST-1) and `l1_non_eval_run_principal_rejected` (L1-POST-6) against a feature
  env with team-eval. Verify: both pass via `agora_env.py`.
- [x] 2.2 Feature `eval_synthetic`: scenarios `generator_fills_datasets` (GEN-1), `experiment_traces_tagged_synthetic` (EXP-1, EXP-7) and
  `buyer_request_not_synthetic` (EXP-4) with `llm-fake` and the `langfuse` profile. Verify: all three pass.
- [x] 2.3 Add a fixture that calls team-eval and team-ai over internal gRPC with principal metadata for `service-team-ai` and
  `service-eval-synth` (no tokens). Verify: used by 2.1 and 2.2.
