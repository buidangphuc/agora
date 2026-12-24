## ADDED Requirements

### Requirement: Corrections of a sale are not purchases

The feature store SHALL read only the rows of `order_facts.parquet` with status `PAID`. A `CANCELLED` or `REFUNDED` row carries the
time of the sale, so it SHALL NOT change a feature or a dataset: a run with an `AS_OF` before the cancel would otherwise know
the future.

#### Scenario: Net order facts: A correction row leaves the features unchanged
- **WHEN** the job runs over an export with a paid order and again after a CANCELLED and a REFUNDED row were added to it
- **THEN** every feature row is the same in both runs and a correction row is not counted as an order
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_order_corrections.py` `test_correction_rows_leave_the_features_unchanged`
