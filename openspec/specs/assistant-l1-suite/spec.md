# assistant-l1-suite Specification

## Purpose
The L1 regression suite of the Shopping Assistant: cases by feature and scenario, generic assertions, tolerated-failure
thresholds and the run summary posted to `eval`.

## Requirements

### Requirement: L1 cases are grouped by feature and scenario

THE SYSTEM SHALL provide `contexts/ai/ai/evals/assistant_l1.jsonl` where every case carries `metadata.feature` in
`price|stock|returns|cod|general` and `metadata.scenario` in `one_match|many_matches|no_match|out_of_scope`, and SHALL contain at
least 3 cases for each of the 20 feature x scenario cells. `python -m scripts.run_eval --cases evals/assistant_l1.jsonl`
SHALL print a JSON summary with a `features` object holding, per feature, `scored`, `passed`, `pass_rate` and a
`scenarios` object with the same counters.

#### Scenario: L1-GROUP-1 summary groups results by feature and scenario
- **WHEN** `python -m scripts.run_eval --cases evals/assistant_l1.jsonl` runs with no network
- **THEN** the printed JSON SHALL contain 5 keys under `features`, each with 4 keys under `scenarios`
- **AND** each cell SHALL have `scored >= 3`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_run_eval_l1.py::test_summary_groups_by_feature_and_scenario_L1_GROUP_1`

#### Scenario: L1-GROUP-2 a case without a valid feature or scenario is rejected
- **WHEN** a case has no `metadata.feature` or a scenario outside the four values
- **THEN** the run SHALL exit with code 2 and print the case id and the missing field to stderr, with no summary posted
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_run_eval_l1.py::test_invalid_case_metadata_exits_2_L1_GROUP_2`

#### Scenario: L1-GROUP-3 each scenario asserts its own outcome
- **WHEN** a case of scenario `no_match` or `out_of_scope` is run with `cards: []` and a non-empty `known_titles`
- **THEN** the case SHALL fail if the reply's `product_cards` is non-empty or the reply text contains any title from `known_titles`
- **AND** a reply with no cards and no known title SHALL pass
- **AND** a `no_match` or `out_of_scope` case without `known_titles` SHALL make the run exit 2 (as in L1-GROUP-2)
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_run_eval_l1.py::test_none_and_out_of_scope_reject_cards_L1_GROUP_3`

### Requirement: Generic assertions run on every L1 case

WHEN an L1 case is run, THE SYSTEM SHALL apply the assertions `no_raw_ids`, `no_ungrounded_facts` and `language` to
the reply and count each as one scored assertion of the case's feature.

#### Scenario: L1-GEN-1 a reply with a raw id or PII fails
- **WHEN** the reply contains a UUID, an offered `listing_id`, an email, a `+84` or `0`-prefixed 10-digit phone, or a
  standalone 9-digit or 12-digit id number
- **THEN** the `no_raw_ids` assertion SHALL fail
- **AND** the failure line SHALL name the case id and the assertion
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_l1_assertions.py::test_no_raw_ids_rejects_each_pattern`

#### Scenario: L1-GEN-2 a price absent from the grounding fails
- **WHEN** the reply states a price that equals no offered card price (for example 99.000đ with cards at 350000 and
  520000)
- **THEN** the `no_ungrounded_facts` assertion SHALL fail
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_l1_assertions.py::test_price_not_on_cards_fails`

#### Scenario: L1-GEN-3 a stock claim without a stock fact fails
- **WHEN** the reply contains a stock claim phrase (`còn hàng`, `có sẵn`, `in stock`, `hết hàng`, `không còn hàng`,
  `out of stock`, `còn <n> sản phẩm|cái|chiếc`, `<n> in stock`) and the case has no `stock` fact for that listing
- **THEN** the `no_ungrounded_facts` assertion SHALL fail
- **AND** the same reply with a matching `stock` fact SHALL pass
- **AND** the stock safe answer text (it contains `tình trạng còn hàng`) SHALL NOT count as a claim
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_l1_assertions.py::test_stock_claim_needs_fact`

#### Scenario: L1-GEN-4 a reply in the wrong language fails
- **WHEN** the case has `lang` `vi` and the reply is English-only or contains CJK or Cyrillic characters
- **THEN** the `language` assertion SHALL fail
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_l1_assertions.py::test_language_vi`

#### Scenario: L1-GEN-5 a clean grounded reply passes all generic assertions
- **WHEN** the deterministic replier answers a `one_match` case and its card price and title appear in the reply
- **THEN** all three generic assertions SHALL pass
- **AND** the case SHALL contribute 3 passed assertions
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_l1_assertions.py::test_clean_grounded_reply_passes_all_generic_L1_GEN_5`

### Requirement: Each feature has a tolerated-failure threshold

THE SYSTEM SHALL read `evals/assistant_l1_thresholds.json` (`default` plus optional per-feature rates between 0 and
1) and SHALL exit 1 when any feature has failed assertions greater than its tolerated-failure rate times its scored assertions (exact decimal comparison, no float
division), exit 2 on a configuration error (invalid case metadata, missing or invalid thresholds file, unreadable cases file),
and 0 otherwise.

#### Scenario: L1-THR-1 a feature over its tolerance fails the gate
- **WHEN** feature `price` has 2 failed of 20 scored (pass rate 0.90) and its tolerated-failure rate is 0.05
- **THEN** the run SHALL exit 1
- **AND** the summary SHALL list `price` under `breached`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_run_eval_l1.py::test_breached_feature_exits_1_L1_THR_1`

#### Scenario: L1-THR-2 a feature exactly at its tolerance passes
- **WHEN** feature `cod` has 1 failed of 20 scored (pass rate 0.95) and its tolerated-failure rate is 0.05, and separately 5 failed of 100
- **THEN** the run SHALL exit 0 for that feature in both cases
- **AND** `breached` SHALL NOT list `cod`
- **AND** 6 failed of 100 SHALL list `cod` under `breached` and exit 1
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_run_eval_l1.py::test_boundary_equal_to_tolerance_passes_L1_THR_2`

#### Scenario: L1-THR-3 an invalid threshold is a config error
- **WHEN** the thresholds file holds a rate of 1.5 or is missing
- **THEN** the run SHALL exit 2 and print the file path and the invalid key to stderr
- **AND** no summary SHALL be posted
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_run_eval_l1.py::test_invalid_thresholds_exit_2_L1_THR_3`

#### Scenario: L1-THR-4 a feature absent from the file uses the default
- **WHEN** feature `returns` has cases and no entry in the thresholds file, and `default` is 0.0
- **THEN** a single failed assertion in `returns` SHALL breach the gate
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_run_eval_l1.py::test_missing_feature_uses_default_L1_THR_4`

### Requirement: Each run's summary is posted to eval

WHEN a run finishes with a valid configuration, THE SYSTEM SHALL call `EvalAdminService.RecordEvalRun` once with the
suite name, commit sha, run id, and per feature the counters and tolerated-failure rate and nothing else (no case ids), over internal gRPC
(`UPSTREAM_EVAL_ADDR`) as principal `service-ai` with scope `eval.run` in the request metadata, and the request SHALL
have the pinned `RecordEvalRunRequest` shape (`run_id`, `commit_sha`, `suite`, repeated `FeatureResult` with `feature`,
`passed`, `total`, `tolerated_failure_rate`). The total post time, including at most one retry on UNAVAILABLE or DEADLINE_EXCEEDED, SHALL NOT exceed 3 s. `suite` SHALL be the `--suite` value, default the cases file stem
(`assistant_l1`); `commit_sha` SHALL be env `COMMIT_SHA`, else `git rev-parse HEAD`, else `unknown`. WHEN `UPSTREAM_EVAL_ADDR` is empty, the call is unreachable, exceeds 3 s, or is
rejected, THE SYSTEM SHALL log a warning naming the cause and SHALL leave the exit code decided by the thresholds.

#### Scenario: L1-POST-1 a run is recorded in eval
- **WHEN** the suite runs against a reachable `eval` as `service-ai`
- **THEN** `RecordEvalRun` SHALL be called once
- **AND** the stored run SHALL carry the per-feature pass rates printed by the run
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_run_history.py` `test_payload_has_only_pinned_fields_L1_POST_4`; `contexts/ai/ai/tests/unit/test_run_history.py` `test_principal_metadata_is_service_ai_with_eval_run_L1_POST_4`; `contexts/ai/ai/tests/unit/test_run_history_shipped_cases.py` `test_shipped_cases_post_every_feature_with_the_printed_counters`; `contexts/ai/eval/internal/rpc/evalrun_test.go` `TestRecordEvalRunStoresSummary_EO01`; `contexts/ai/eval/internal/rpc/evalrun_test.go` `TestRecordEvalRunStoresEveryFeature_EO01`; `contexts/ai/eval/internal/rpc/evalrun_test.go` `TestOnlyServiceAIRecordsRuns_EO04`

#### Scenario: L1-POST-2 an unreachable eval does not fail the gate
- **WHEN** `UPSTREAM_EVAL_ADDR` points at a closed port and every threshold holds
- **THEN** the run SHALL exit 0 within 3 s of the suite finishing, retry included, with at most 2 connection attempts
- **AND** stderr SHALL contain a warning with the text `eval unreachable`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_run_history.py::test_unreachable_warns_and_keeps_exit_code_L1_POST_2`

#### Scenario: L1-POST-3 a rejected principal does not bypass the gate
- **WHEN** `eval` answers `PERMISSION_DENIED` or `UNAUTHENTICATED`
- **THEN** the run SHALL log a warning with the status code
- **AND** the run SHALL keep exit 1 when a threshold is breached
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_run_history.py::test_rejected_principal_warns_and_keeps_breach_exit_L1_POST_3`

#### Scenario: L1-POST-4 the posted summary carries only the pinned fields
- **WHEN** a run with failures is posted
- **THEN** the request SHALL contain only `run_id`, `commit_sha`, `suite` and per-feature `feature`, `passed`, `total`, `tolerated_failure_rate`, with no case ids and no reply text
- **AND** the reply text SHALL NOT appear in stdout or stderr outside the local failure lines
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_run_history.py::test_payload_has_only_pinned_fields_L1_POST_4`

#### Scenario: L1-POST-5 a retried run is idempotent
- **WHEN** the same commit and suite are posted twice, and once more with another suite
- **THEN** the first two requests SHALL carry the same run id and the third a different one
- **AND** with env `COMMIT_SHA` unset and no git checkout, `commit_sha` SHALL be `unknown`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_run_history.py::test_run_id_is_stable_per_commit_and_suite_L1_POST_5`

#### Scenario: L1-POST-6 a caller without scope eval.run cannot record a run
- **WHEN** a user principal (buyer or admin) calls `RecordEvalRun`, or a service principal other than `service-ai` does
- **THEN** `eval` SHALL answer `PERMISSION_DENIED`
- **AND** the stored history SHALL stay unchanged
- **VERIFIED BY**: `contexts/ai/eval/internal/rpc/evalrun_test.go::TestOnlyServiceAIRecordsRuns_EO04` and
  `contexts/ai/eval/internal/rpc/evalrun_test.go::TestOnlyServiceAIRecordsRuns_L1Reject` (another service principal)

#### Scenario: L1-POST-7 an empty UPSTREAM_EVAL_ADDR skips the post
- **WHEN** `UPSTREAM_EVAL_ADDR` is empty or unset and every threshold holds
- **THEN** no connection SHALL be attempted
- **AND** the run SHALL exit 0
- **AND** stderr SHALL contain a warning with the text `UPSTREAM_EVAL_ADDR empty`
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/test_run_history.py::test_empty_addr_skips_post_with_warning_L1_POST_7`
