## MODIFIED Requirements

### Requirement: The eval gate runs the deterministic cases

`make eval` in ai SHALL grade the replies of the shopping assistant over fixed cards, with the mock replier and the deterministic
evaluators, on two case files: `evals/assistant_grounding.jsonl` and `evals/assistant_l1.jsonl`. It SHALL print one JSON report per file and
exit zero only at a pass rate of 100% on both, so one broken case fails the gate. A case that needs a judge SHALL be skipped, and
reported as skipped, when `JUDGE_CHAT_MODEL` is empty.

Known gap: the gate has no chat resilience cases (primary 429 fallback, all targets failing, a failure after the first chunk; these are
covered by ai's unit tests only) and does not fail on an unscored judge case.

#### Scenario: The eval gate scores the deterministic cases

- **WHEN** `make eval` runs in ai with no judge configured
- **THEN** it exits zero, every case of both files is scored and both pass rates are 100%
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_run_eval_entry.py` `test_make_eval_grades_the_assistant_cases`

#### Scenario: One broken case fails the eval gate

- **WHEN** the assistant names a product and a price outside the cards in the reply to one case of either file
- **THEN** `make eval` exits non-zero and the report names that case
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_run_eval_entry.py` `test_make_eval_fails_when_one_case_breaks`

#### Scenario: A judge case is skipped without a judge model

- **WHEN** a case file with one deterministic case and one judge case runs while `JUDGE_CHAT_MODEL` is empty
- **THEN** the report counts one scored and one skipped case
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_run_eval_entry.py` `test_a_judge_case_is_skipped_without_a_judge_model`
