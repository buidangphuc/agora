## MODIFIED Requirements

### Requirement: Each run writes an offline snapshot and a manifest

Each run SHALL write one `manifest.json` under `<offline dir>/runs/<as_of>/`, except a refused repeat of an accepted `as_of`: it SHALL leave the accepted `manifest.json` unchanged and write its own manifest as `refused.json` beside it, which the next accepted run of that `as_of` removes. A run whose row counts are accepted SHALL also write one Parquet snapshot per view and version under
`<offline dir>/<view>/v<version>/as_of=<as_of>.parquet`. A refused run SHALL NOT put any file in a view directory, and the `snapshot` of each view in its manifest SHALL be null. The manifest SHALL record:
- `as_of`;
- the row count per view;
- the SHA-256 of each view's SQL definition;
- the input watermark, which is the latest `ingested_at` read.

Snapshots of earlier runs SHALL be kept.

#### Scenario: A run leaves a snapshot and a manifest

- **WHEN** the materialisation job runs twice with different `AS_OF` values
- **THEN** two snapshots exist for each view, and each manifest names its `as_of`, a positive row count and a 64-hex
  definition hash
- **VERIFIED BY**: `platform-featurestore/tests/test_materialize.py` `test_snapshot_manifest_and_online`, `platform-featurestore/tests/test_materialize.py` `test_two_runs_keep_both_snapshots`

## ADDED Requirements

### Requirement: A refused run is invisible to readers

`materialize` SHALL decide whether the row counts are refused before it publishes anything. A refused run SHALL write only its manifest: no snapshot, no online key, no online deletion and no `current` or `meta` pointer. Readers that take the latest snapshot SHALL therefore resolve the last accepted run. The online keys of the last accepted run keep their remaining TTL; a refused run does not extend it.

#### Scenario: Recsys resolves the last accepted snapshot after a refused run

- **WHEN** one run is accepted, the next run is refused for a sharp drop or for empty required views, and platform-recsys resolves its feature and attribute snapshots
- **THEN** it resolves the snapshots of the accepted run
- **VERIFIED BY**: `platform-featurestore/tests/test_refused_run_visibility.py` `test_recsys_resolves_the_accepted_snapshot_after_a_refused_run`

#### Scenario: A refused run publishes nothing

- **WHEN** a run is refused, with or without an earlier accepted run
- **THEN** the view directories and every `fs:*` key are exactly as before, and the manifest is marked `row_counts_refused` with null snapshots
- **VERIFIED BY**: `platform-featurestore/tests/test_refused_run_visibility.py` `test_a_refused_run_publishes_no_file_and_no_online_key`, `platform-featurestore/tests/test_refused_run_visibility.py` `test_a_first_run_that_is_refused_leaves_nothing_to_read`

#### Scenario: Accepting a refused drop publishes it

- **WHEN** a refused run is repeated with the same `AS_OF` and `FEATURESTORE_MAX_ROW_DROP_PCT=100`
- **THEN** its snapshots are the latest ones and the online keys of users absent from it are gone
- **VERIFIED BY**: `platform-featurestore/tests/test_refused_run_visibility.py` `test_an_accepted_run_after_a_refused_one_is_published`

### Requirement: An empty or sharply smaller view fails parity

`materialize` SHALL check the row counts of its manifest, and `python -m featurestore parity` SHALL check those of the latest manifest, `refused.json` included. Both SHALL exit 3, naming the view, its rows and the previous rows, when:
- `user_activity` or `item_popularity` (any version) has zero rows;
- any view has lost more than `FEATURESTORE_MAX_ROW_DROP_PCT` percent (default 50, an integer from 0 to 100) of the rows it had in the previous manifest. A drop of exactly that percentage passes, and 100 turns this check off.

The previous manifest is the one with the greatest `as_of` before the checked run whose row counts were not refused. A refused run SHALL be marked `row_counts_refused` in its manifest and SHALL record its refusals there, and `parity` SHALL repeat the recorded refusals. A retry SHALL be compared with the last accepted run, also when the refused run died before it wrote its manifest. The manifest SHALL record the threshold of its run as `max_row_drop_pct`, and `parity` SHALL use that threshold; a manifest without it is judged by the environment. A view version with no rows in the previous manifest has no drop check. A `FEATURESTORE_MAX_ROW_DROP_PCT` outside the range SHALL exit 2.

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

#### Scenario: A refused repeat keeps the accepted baseline

- **WHEN** a run with 10 `user_activity` rows is accepted, the same `AS_OF` is run again on an empty export, and a later `AS_OF` has 2 rows
- **THEN** the repeat exits 3 and leaves the accepted manifest unchanged, `parity` exits 3 until the `AS_OF` is accepted again, and the later run exits 3 naming 10 previous rows
- **VERIFIED BY**: `platform-featurestore/tests/test_refused_run_visibility.py` `test_a_refused_repeat_keeps_the_accepted_manifest_as_the_baseline`, `platform-featurestore/tests/test_refused_run_visibility.py` `test_an_accepted_repeat_clears_the_refusal_beside_its_manifest`

#### Scenario: A shrunken run that dies is not a baseline

- **WHEN** a run with a sharp drop dies while writing its manifest, or runs while Redis is down, and the job runs again on the same inputs with a later `AS_OF`
- **THEN** no snapshot of the first of these runs exists and the second exits 3
- **VERIFIED BY**: `platform-featurestore/tests/test_row_counts.py` `test_a_shrunken_run_that_dies_writing_its_manifest_is_not_a_baseline`, `platform-featurestore/tests/test_refused_run_visibility.py` `test_a_refused_run_does_not_need_redis_and_is_not_a_baseline`

#### Scenario: Parity agrees with the run it checks

- **WHEN** a run accepted a drop with `FEATURESTORE_MAX_ROW_DROP_PCT=100` and `python -m featurestore parity` runs with the default threshold
- **THEN** it exits 0, while on a run refused for the same drop it exits 3 with the refusal lines of that run
- **VERIFIED BY**: `platform-featurestore/tests/test_row_counts.py` `test_parity_on_an_accepted_drop_passes_with_the_default_threshold`, `platform-featurestore/tests/test_row_counts.py` `test_parity_on_a_refused_drop_still_fails`, `platform-featurestore/tests/test_refused_run_visibility.py` `test_parity_repeats_the_refusal_of_the_run`

#### Scenario: An operator accepts a real drop

- **WHEN** the refused run is repeated with `FEATURESTORE_MAX_ROW_DROP_PCT=100`
- **THEN** it exits 0 and later runs with the default threshold are compared with it
- **VERIFIED BY**: `platform-featurestore/tests/test_row_counts.py` `test_a_raised_threshold_accepts_the_drop_and_becomes_the_baseline`
