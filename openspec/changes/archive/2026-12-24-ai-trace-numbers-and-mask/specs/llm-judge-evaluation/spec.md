## MODIFIED Requirements

### Requirement: A dataset experiment scores the chatbot offline

WHEN `python -m langfuse_setup experiment --dataset chat-mock --run-name <name>` runs against the local stack, THE SYSTEM
SHALL record a Langfuse dataset experiment run named `<name>`. For each dataset item it SHALL send the item as a chat
message through the gateway as a registered test buyer, and record an experiment item trace tagged `chat` whose output is
the chatbot's reply. It SHALL print a JSON summary `{"run_name", "items", "pass_rates"}` with the item count and, per judge,
the share of items whose verdict is `pass` (the category of a score, or `true` for a BOOLEAN score), once the verdicts have arrived (timeout 300 s). IF a run with the same name
already exists, THEN THE SYSTEM SHALL exit non-zero without sending any message.

#### Scenario: An experiment run is recorded and judged
- **WHEN** the experiment command runs with a fresh run name on a bootstrapped local stack
- **THEN** Langfuse SHALL hold a dataset run of that name with one item trace per dataset item, and the printed summary
  SHALL report that item count and four pass rates, each a number in [0, 1]
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment.py::test_full_run_summarises_scores`

#### Scenario: Pass rate counts verdicts
- **WHEN** the summary is computed for 4 items whose `relevance` verdicts are `pass`, `pass`, `pass`, `fail`
- **THEN** `pass_rates.relevance` SHALL equal 0.75
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment.py::test_pass_rate_counts_pass_verdicts`

#### Scenario: A duplicate run name is refused
- **WHEN** the experiment command runs again with the same run name
- **THEN** it SHALL exit non-zero and Langfuse SHALL record no new trace for that run
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment.py::test_duplicate_run_name_refused`

#### Scenario: An experiment run is recorded and scored
- **WHEN** the experiment command runs with a fresh run name on a bootstrapped local stack
- **THEN** one item trace per dataset item SHALL be recorded, and the printed summary SHALL report that item count and one
  pass rate per judge
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment.py::test_full_run_summarises_scores`

#### Scenario: A boolean score is a verdict
- **WHEN** the judges answer with BOOLEAN scores, or a score row carries `stringValue`
- **THEN** `true` SHALL count as `pass`, `false` as `fail`, and `stringValue` SHALL win over `value`, without waiting for the timeout
- **VERIFIED BY**: `contexts/ai/langfuse-setup/tests/test_experiment.py` `test_a_verdict_is_read_without_waiting`
