## MODIFIED Requirements

### Requirement: platform-featurestore drops pseudonymised entities and stale user rows

The featurestore input views `events`, `facts` and `orders` SHALL exclude rows whose `user_key`, `user_id` or `buyer_id` starts with `erased:`; `registry/sql/*` and `registry/features.lock` SHALL stay unchanged. After writing the new rows and before moving the `current` and `meta` pointers, `materialize` SHALL delete every online key of the views `user_activity` and `user_preferences` whose entity is absent from the new snapshot. A run refused for its row counts publishes no snapshot and SHALL delete no online key; the keys of a user erased since the last accepted run SHALL then go with the next accepted run, or when their `FEATURESTORE_ONLINE_TTL_SECONDS` (48 h) ends, whichever is first. The offline snapshot and the `als_interactions@v1` dataset SHALL contain no `erased:` entity.

#### Scenario: AUE-24 A user erased upstream disappears from the online store
- **WHEN** `materialize` runs on inputs where U's rows were re-keyed to `erased:<hex>` and Redis DB 2 still holds `fs:user_activity:v2:<U>` and `fs:user_preferences:v1:<U>` from the previous run
- **THEN** both keys are gone, no key with entity `erased:<hex>` exists, other users' keys are present, and the parity gate passes
- **VERIFIED BY**: `platform-e2e/tests/e2e/features/analytics/user_erasure_stores.feature` `AUE-33 End to end across the stores`

#### Scenario: AUE-25 Pseudonymised rows do not become features or training rows
- **WHEN** `materialize` and `dataset` run on inputs containing rows with `user_key` = `erased:<hex>`
- **THEN** the offline `user_activity`, `user_preferences` and `als_interactions` outputs contain zero rows for that key and `paid_orders_30d` counts nobody for `buyer_id` = `erased:<hex>`
- **VERIFIED BY**: `platform-featurestore/tests/test_erasure_inputs.py` `test_pseudonymised_rows_excluded_from_views_and_dataset_AUE_25`

#### Scenario: AUE-26 Item views and registry hashes are unchanged
- **WHEN** `materialize` runs and `registry/features.lock` is verified
- **THEN** the item views' online keys are not deleted by the reconcile and the lock check passes without a hash change
- **VERIFIED BY**: `platform-featurestore/tests/test_erasure_inputs.py` `test_item_views_and_registry_hashes_unchanged_AUE_26`

#### Scenario: AUE-27 A Redis failure during the reconcile fails the run
- **WHEN** Redis errors while deleting stale user keys
- **THEN** `materialize` exits non-zero and does not write the `current` and `meta` pointers
- **VERIFIED BY**: `platform-featurestore/tests/test_erasure_reconcile.py` `test_redis_failure_during_reconcile_fails_run_AUE_27`

#### Scenario: A refused run neither deletes nor renews online keys
- **WHEN** a run is refused for a sharp row drop
- **THEN** no online key is written or deleted, so the keys of the last accepted run expire on their own TTL
- **VERIFIED BY**: `platform-featurestore/tests/test_refused_run_visibility.py` `test_a_refused_run_publishes_no_file_and_no_online_key`
