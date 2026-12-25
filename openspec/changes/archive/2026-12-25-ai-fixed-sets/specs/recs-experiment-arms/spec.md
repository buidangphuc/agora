## MODIFIED Requirements

### Requirement: An arm may change the ranker only

A variant attachment MAY carry `ranking.model`; when it names an implemented ranking model, that model SHALL replace the
placement's for that request. Every other attachment key SHALL be ignored, so an arm cannot change the candidate ladder,
the generation, filters or feature-store use. An attachment that is not a JSON object, or whose `ranking` does not name an
implemented model, SHALL be rejected as a whole: the default ranker serves, the arm is `<flag>:unassigned`, and one warning is
logged. So an experiment never reports a variant whose setting did not run.

#### Scenario: The similarity arm changes the ranker segment

- **WHEN** a visitor is assigned the `similarity` variant whose attachment is `{"ranking":{"model":"cosine_rank"}}`
- **THEN** the ranker segment of `model_version` is `similarity` and the tier segment is the one the default ladder would produce
- **VERIFIED BY**: `e2e/tests/e2e/features/recommendations/experiment_arms.feature` `The similarity arm changes the ranker segment`

#### Scenario: An attachment cannot change the ladder

- **WHEN** a variant attachment is `{"ranking":{"model":"cosine_rank"},"candidate_ladder":[{"strategy":"global_popular"}],"in_stock_only":false}`
- **THEN** the candidate ladder and filters used are the placement's, and only the ranker changes
- **VERIFIED BY**: contexts/ai/ai/tests/unit/test_experiment_arms.py `test_attachment_cannot_change_ladder`

#### Scenario: An unknown ranking model in an attachment is ignored

- **WHEN** a variant attachment is `{"ranking":{"model":"lambdamart"}}`
- **THEN** the default ranker serves and the arm segment is `<flag>:unassigned`
- **VERIFIED BY**: contexts/ai/ai/tests/unit/test_experiment_arms.py `test_unknown_ranking_model_ignored`

#### Scenario: An attachment without a known model is unassigned

- **WHEN** Flipt answers a variant whose attachment is not JSON, is not an object, or has a `ranking` without a known model
- **THEN** the assignment is `unassigned` and one warning `recs_arm.attachment_rejected` names the flag
- **VERIFIED BY**: contexts/ai/ai/tests/unit/test_experiment_arms.py `test_an_attachment_without_a_known_model_is_rejected`
