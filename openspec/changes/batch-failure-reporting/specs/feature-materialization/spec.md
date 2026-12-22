## ADDED Requirements

### Requirement: An empty or sharply smaller view fails parity

`materialize` SHALL check the row counts of its manifest, and `python -m featurestore parity` SHALL check those of the latest manifest. Both SHALL exit 3, naming the view, its rows and the previous rows, when:
- `user_activity` or `item_popularity` (any version) has zero rows;
- any view has lost more than `FEATURESTORE_MAX_ROW_DROP_PCT` percent (default 50, an integer from 0 to 100) of the rows it had in the previous manifest. A drop of exactly that percentage passes, and 100 turns this check off.

The previous manifest is the one with the greatest `as_of` before the checked run whose row counts were not refused. A refused run SHALL be marked `row_counts_refused` in its manifest before anything is written online, so a retry is compared with the last accepted run even when the refused run failed during the online write. The manifest SHALL record the threshold of its run as `max_row_drop_pct`, and `parity` SHALL use that threshold; a manifest without it is judged by the environment. A refused run still writes its snapshot and its online keys. A view version with no rows in the previous manifest has no drop check. A `FEATURESTORE_MAX_ROW_DROP_PCT` outside the range SHALL exit 2.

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

#### Scenario: A shrunken run that fails online is not a baseline

- **WHEN** a run with a sharp drop fails while writing to Redis, and the job runs again on the same inputs with a later `AS_OF`
- **THEN** the second run exits 3
- **VERIFIED BY**: `platform-featurestore/tests/test_row_counts.py` `test_a_shrunken_run_that_dies_in_the_online_write_is_not_a_baseline`

#### Scenario: Parity agrees with the run it checks

- **WHEN** a run accepted a drop with `FEATURESTORE_MAX_ROW_DROP_PCT=100` and `python -m featurestore parity` runs with the default threshold
- **THEN** it exits 0, while on a run refused for the same drop it exits 3
- **VERIFIED BY**: `platform-featurestore/tests/test_row_counts.py` `test_parity_on_an_accepted_drop_passes_with_the_default_threshold`, `platform-featurestore/tests/test_row_counts.py` `test_parity_on_a_refused_drop_still_fails`

#### Scenario: An operator accepts a real drop

- **WHEN** the refused run is repeated with `FEATURESTORE_MAX_ROW_DROP_PCT=100`
- **THEN** it exits 0 and later runs with the default threshold are compared with it
- **VERIFIED BY**: `platform-featurestore/tests/test_row_counts.py` `test_a_raised_threshold_accepts_the_drop_and_becomes_the_baseline`
