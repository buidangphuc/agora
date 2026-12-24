## ADDED Requirements

### Requirement: A GBDT run fits only the models it uses

A promotable GBDT run SHALL fit two models: one on the training part of the temporal split, which is scored on the holdout, and
one on every row, which is published. The stage SHALL read only the dataset columns it needs for the join, the label, the
position and the split; `session_source`, `session_medium` and `session_campaign` SHALL NOT influence the run report or the
model.

#### Scenario: A promotable run fits the model twice

- **WHEN** the GBDT stage runs over a dataset whose candidate is promotable
- **THEN** it fits exactly two models, the first on the training rows and the second on all rows
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_ranker_stage.py` `test_a_promotable_run_fits_the_model_twice`

#### Scenario: Session columns in the ranking dataset change nothing

- **WHEN** the GBDT stage runs over the same ranking dataset once without and once with `session_source`, `session_medium` and `session_campaign`
- **THEN** the run reports are equal and have no context fields, and the two artifacts are equal except for their training time
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_ranker_stage.py` `test_session_columns_in_the_dataset_change_neither_the_report_nor_the_model`
