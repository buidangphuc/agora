## ADDED Requirements

### Requirement: An empty or sharply smaller view fails parity

After writing, `materialize` SHALL check the row counts of its manifest, and `python -m featurestore parity` SHALL check those of the latest manifest. Both SHALL exit 3, naming the view, its rows and the previous rows, when:
- `user_activity` or `item_popularity` (any version) has zero rows;
- any view has lost more than `FEATURESTORE_MAX_ROW_DROP_PCT` percent (default 50, an integer from 0 to 100) of the rows it had in the previous manifest. A drop of exactly that percentage passes, and 100 turns this check off.

The previous manifest is the one with the greatest `as_of` before the checked run whose row counts were not refused. A refused run SHALL be marked `row_counts_refused` in its manifest, so a retry is compared with the last accepted run. A view version with no rows in the previous manifest has no drop check. A `FEATURESTORE_MAX_ROW_DROP_PCT` outside the range SHALL exit 2.

#### Scenario: An empty export fails the run

- **WHEN** the inputs exist but hold no rows, and the job runs
- **THEN** it exits 3 naming `user_activity` and `item_popularity` with 0 rows, and does not print `parity ok`
- **VERIFIED BY**: `platform-featurestore/tests/test_row_counts.py` `test_an_empty_export_fails_parity`, `platform-featurestore/tests/test_row_counts.py` `test_one_empty_required_view_fails_parity`

#### Scenario: The parity command refuses an empty required view

- **WHEN** the latest manifest records 0 rows for `item_popularity` and `python -m featurestore parity` runs
- **THEN** it exits 3
- **VERIFIED BY**: `platform-featurestore/tests/test_row_counts.py` `test_the_parity_command_refuses_a_manifest_with_an_empty_required_view`

#### Scenario: A sharp drop against the previous run fails parity

- **WHEN** one run has 10 `user_activity` rows and the next has 4
- **THEN** the second run exits 3 naming the view, 4 rows and 10 previous rows, while a run with 5 rows passes
- **VERIFIED BY**: `platform-featurestore/tests/test_row_counts.py` `test_a_sharp_drop_against_the_previous_manifest_fails_parity`, `platform-featurestore/tests/test_row_counts.py` `test_a_drop_at_the_threshold_passes`

#### Scenario: A retry does not accept a refused drop

- **WHEN** a run was refused for a sharp drop and the job runs again on the same inputs with a later `AS_OF`
- **THEN** it exits 3 again
- **VERIFIED BY**: `platform-featurestore/tests/test_row_counts.py` `test_a_retry_is_not_compared_with_the_refused_run`

#### Scenario: An operator accepts a real drop

- **WHEN** the refused run is repeated with `FEATURESTORE_MAX_ROW_DROP_PCT=100`
- **THEN** it exits 0 and later runs with the default threshold are compared with it
- **VERIFIED BY**: `platform-featurestore/tests/test_row_counts.py` `test_a_raised_threshold_accepts_the_drop_and_becomes_the_baseline`
