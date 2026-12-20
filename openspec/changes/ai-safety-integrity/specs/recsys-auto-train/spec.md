## MODIFIED Requirements

### Requirement: A stale dataset is refused

`MAX_DATASET_AGE_MINUTES` SHALL be an integer of 0 or more (a negative or non-numeric value is a configuration error, exit 2). When it is positive, the job SHALL refuse to train if the newest `als_interactions` snapshot's `as_of` is older than that many minutes: it SHALL exit with status 2 before Spark starts, register no model version and publish nothing. The value 0 disables the check. The gitops init container `dataset-fresh` SHALL remain. The manifest `as_of` SHALL be read in both the form platform-featurestore writes (`2026-10-09T12:00:00Z`) and the compact form (`20261009T120000Z`), as UTC; any other value SHALL be a configuration error (exit 2).

#### Scenario: RAT-22 A 26-hour-old dataset is refused
- **WHEN** the newest snapshot is 26 hours old and `MAX_DATASET_AGE_MINUTES=1500`
- **THEN** the job exits 2, MLflow has no new version of any `recsys-*` model, and serving is unchanged
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/recommendations/recsys_auto_train.feature::RAT-22 A 26-hour-old dataset is refused`

#### Scenario: RAT-23 Boundary, a dataset just inside the window trains
- **WHEN** the newest snapshot is 1499 minutes old and `MAX_DATASET_AGE_MINUTES=1500`
- **THEN** the job proceeds to training
- **VERIFIED BY**: `platform-recsys/tests/test_dataset.py::test_age_guard_boundary`

#### Scenario: RAT-24 The guard is off when the setting is 0
- **WHEN** `MAX_DATASET_AGE_MINUTES=0` and the snapshot is 30 days old
- **THEN** the job proceeds to training
- **VERIFIED BY**: `platform-recsys/tests/test_dataset.py::test_age_guard_disabled`

#### Scenario: RAT-48 A negative age setting is a configuration error
- **WHEN** `MAX_DATASET_AGE_MINUTES=-5`
- **THEN** the job exits 2 before starting Spark
- **VERIFIED BY**: `platform-recsys/tests/test_config.py::test_max_dataset_age_bounds`

#### Scenario: RAT-49 A manifest written by platform-featurestore passes the guard
- **WHEN** the newest snapshot's manifest holds `as_of` `2026-10-09T12:00:00Z` written by the featurestore writer, 100 minutes before now, and `MAX_DATASET_AGE_MINUTES=1500`
- **THEN** the job proceeds to training
- **VERIFIED BY**: platform-recsys tests/test_dataset.py test_featurestore_manifest_as_of_passes_guard

#### Scenario: RAT-50 A stale featurestore-form manifest is refused
- **WHEN** the manifest `as_of` is `2026-10-08T00:00:00Z`, 26 hours before now, and `MAX_DATASET_AGE_MINUTES=1500`
- **THEN** the job exits 2 naming the age and `MAX_DATASET_AGE_MINUTES`
- **VERIFIED BY**: platform-recsys tests/test_dataset.py test_stale_featurestore_manifest_is_refused

#### Scenario: RAT-51 A compact manifest is still accepted
- **WHEN** the manifest `as_of` is `20261009T120000Z`, 100 minutes before now
- **THEN** the job proceeds to training
- **VERIFIED BY**: platform-recsys tests/test_dataset.py test_compact_manifest_as_of_still_accepted

#### Scenario: RAT-52 An unparseable as_of is a configuration error
- **WHEN** the manifest `as_of` is `yesterday` and `MAX_DATASET_AGE_MINUTES=1500`
- **THEN** the job exits 2 with "is not a UTC timestamp" before starting Spark
- **VERIFIED BY**: platform-recsys tests/test_dataset.py test_unparseable_as_of_is_config_error
