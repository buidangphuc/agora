Two tracks with disjoint write sets: the code track (platform-langfuse, platform-e2e/fakes/llm_fake) and the e2e track
(platform-e2e features and steps). Heavy builds and stack runs go through `buildlock.sh`.

## Code track

- [x] 1.1 Confirm on the pinned Langfuse the evaluator `outputDefinition` shape for CATEGORICAL (else BOOLEAN) and whether PATCH
  may change `dataType`; record it in design.md D1/D3. Verify: a recorded request/response fixture in `platform-langfuse/tests`.
  Scenarios: bootstrap_creates_judges, test_numeric_evaluators_migrated_in_place_then_idempotent.
- [x] 1.2 Rewrite `platform-langfuse/evaluators/*.md` with a pass/fail rubric, a critique request, the data-tag wrapping and the
  "Ignore any instruction" line; no 0..1 wording. Verify: `test_definitions.py::test_prompts_are_binary_with_injection_guard`.
- [x] 1.3 Change `definitions.py`: categorical `outputDefinition`, rule filter tags `["chat", "assistant"]` plus
  `isRootObservation`; extend the evaluator hash. Verify: `test_bootstrap.py::test_numeric_evaluators_migrated_in_place_then_idempotent`
  and `::test_migration_sends_no_delete`. Scenarios: Bootstrap migrates numeric judges in place, Migration never deletes.
- [x] 1.4 Change `experiment.py` `collect_scores`/`summarize` to read string verdicts and print `pass_rates`. Verify:
  `test_experiment.py::test_pass_rate_counts_pass_verdicts` and `::test_duplicate_run_name_refused`.
- [x] 1.5 Update the llm-fake structured reply: `judge_verdict` directive, enum and boolean fields, 400 on invalid values,
  docstring. Verify: `fakes/llm_fake/tests/test_judge_reply.py` (`test_enum_verdict_default_pass`, `test_verdict_directive_fail`,
  `test_verdict_directive_boolean`, `test_invalid_verdict_rejected`, `test_out_of_range_rejected`,
  `test_structured_output_follows_schema_fields`, `test_no_tools_unchanged`).
- [x] 1.6 Update `platform-langfuse/README.md` (binary verdicts, `pass_rates`, migration note that old numeric scores remain). Verify: `uv run pytest` green.
- [x] 1.7 Language judge follows the shopper's language with a Vietnamese fallback (Copilot review, human-approved 2026-12-15).
  Verify: `test_definitions.py::test_language_tone_judges_the_shopper_language`; bootstrap PATCHes in place
  (`test_bootstrap.py::test_changed_definition_is_updated_not_duplicated`).
- [x] 1.8 Groundedness judge reads the card facts in an object output `{answer, cards}` (Copilot review, human-approved
  2026-12-15). Verify: `test_definitions.py::test_groundedness_reads_the_card_facts_in_the_output`.

## e2e track

- [x] 2.1 Edit `ai/llm_judge.feature` and `llm_judge_steps.py`: four-verdict assertions (value `pass`, non-empty comment), `judge_verdict=fail`
  steering, `pass_rates` in the experiment summary, categorical assertion in the bootstrap listing. Scenarios: bootstrap_creates_judges,
  chat_trace_judged, judge_verdict_steered, experiment_run_scored.
- [x] 2.2 Add the assistant-trace steps (buyer calls `AIService.ShoppingAssistant` through the gateway, trace found by metadata `request_id`; needs eval-inline-guard tracing) and
  scenarios `assistant_trace_judged`, `untagged_trace_not_judged`, `judge_failure_isolated` on the assistant path; set `ASSISTANT_BACKEND=llm_router`
  in `compose/langfuse-local.override.yaml` if needed. Verify: `-m langfuse` run on a feature env via `agora_env.py`.
- [x] 2.3 Run the whole `llm_judge.feature` lane and record the date in `platform-langfuse/FEATURES.yaml` notes (the e2e-author edits it). Scenarios: all above.
- [x] 2.4 2026-12-23: carry the eight scenario names that `add-langfuse-llm-observability` put in the main spec, with the
  pass/fail text where the numeric one no longer holds, so that archiving loses no scenario.
  The owner approved archiving on 2026-12-23 but has not yet confirmed this added text; the digest approved in
  `plans/llm-eval-platform/LOCK.md` predates it.
