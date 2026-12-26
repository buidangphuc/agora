# ml-stores-erasure Specification

## Purpose
Removes the data of an erased user from the machine-learning stores: recsys, featurestore and ai.

## Requirements

### Requirement: recsys erases the user's serving state

A long-running `python -m recsys.erasure` process SHALL consume `identity.events` in group `recsys.erasure`, act only on `platform.identity.v1.UserErased`, and delete the Redis keys `recs:v1:gen:*:user:<id>`, `recs:v1:user:<id>`, `recs:nearline:user:<id>:items`, `recs:nearline:user:<id>:cats` and `recs:nearline:session:<id>:items` (the session state of events without a session id), and every Qdrant point with payload `user_key` = id in each collection named `user_als_vectors__*`. Offsets SHALL be committed only after the deletions succeeded. Undecodable records and a `UserErased` with an empty `user_id` SHALL go to `identity.events.recsys.dlq` and be committed past. Other envelope types SHALL be skipped.

#### Scenario: AUE-19 Recommendation and nearline keys are removed
- **WHEN** a `UserErased` for U arrives while Redis holds U's keys under two generations, the legacy key and both nearline keys, and Qdrant holds U's vector in the serving user collection
- **THEN** within 60 s zero Redis keys and zero Qdrant points contain U's id, and V's keys and points are unchanged
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_erasure.py` `test_aue19_user_keys_and_points_removed_and_other_user_untouched`; `contexts/ai/recsys/tests/test_erasure.py` `test_aue19_prefix_sharing_id_is_not_deleted`; `contexts/ai/recsys/tests/test_erasure_stores.py` `test_erasing_a_user_leaves_every_other_user_in_the_real_stores`

#### Scenario: AUE-20 Redis or Qdrant failure exits without commit
- **WHEN** Redis or Qdrant is unreachable while handling the event
- **THEN** the process exits non-zero with the offset uncommitted and the restart replays the event to completion
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_erasure.py` `test_aue20_redis_failure_exits_without_commit_and_restart_replays`

#### Scenario: AUE-21 Redelivery and missing keys are no-ops
- **WHEN** the same event is delivered twice, or arrives for a user with no keys
- **THEN** both deliveries succeed, delete nothing further and commit the offset, with no DLQ record
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_erasure.py` `test_aue21_redelivery_and_unknown_user_are_noops_committed_without_dlq`

#### Scenario: AUE-22 Poison record goes to the DLQ
- **WHEN** an undecodable record and a `UserErased` with an empty `user_id` are consumed
- **THEN** both are published to `identity.events.recsys.dlq` and committed past, and no key is deleted
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_erasure.py` `test_aue22_poison_records_go_to_dlq_then_commit_and_delete_nothing`

#### Scenario: AUE-23 Logs carry no raw id
- **WHEN** the event for U is handled with debug logging
- **THEN** the log output contains zero occurrences of U's id and reports deleted-key counts
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_erasure.py` `test_aue23_logs_carry_no_raw_id_and_report_counts`

#### Scenario: AUE-57 Session state without a session id is removed
- **WHEN** tracking events without a session id were applied for U and for a user whose id starts with the id of U, and a `UserErased` for U arrives
- **THEN** `recs:nearline:session:<U>:items` no longer exists and the keys of the other user are unchanged
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_late_events.py` `test_the_erasure_deletes_the_session_state_of_events_without_a_session`

### Requirement: featurestore drops pseudonymised entities and stale user rows

The featurestore input views `events`, `facts` and `orders` SHALL exclude rows whose `user_key`, `user_id` or `buyer_id` starts with `erased:`. After writing the new rows and before moving the `current` and `meta` pointers, `materialize` SHALL delete every online key of the views `user_activity` and `user_preferences` whose entity is absent from the new snapshot. A run refused for its row counts publishes no snapshot and SHALL delete no online key; the keys of a user erased since the last accepted run SHALL then go with the next accepted run, or when their `FEATURESTORE_ONLINE_TTL_SECONDS` (48 h) ends, whichever is first. The offline snapshot and the `als_interactions@v3` dataset SHALL contain no `erased:` entity.

#### Scenario: AUE-24 A user erased upstream disappears from the online store
- **WHEN** `materialize` runs on inputs where U's rows were re-keyed to `erased:<hex>` and Redis DB 2 still holds `fs:user_activity:v3:<U>` and `fs:user_preferences:v2:<U>` from the previous run
- **THEN** both keys are gone, no key with entity `erased:<hex>` exists, other users' keys are present, and the parity gate passes
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_erasure_reconcile.py` `test_erased_user_disappears_from_online_store_AUE_24`

#### Scenario: AUE-25 Pseudonymised rows do not become features or training rows
- **WHEN** `materialize` and `dataset` run on inputs containing rows with `user_key` = `erased:<hex>`
- **THEN** the offline `user_activity`, `user_preferences` and `als_interactions` outputs contain zero rows for that key and `paid_orders_30d` counts nobody for `buyer_id` = `erased:<hex>`
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_erasure_inputs.py` `test_pseudonymised_rows_excluded_from_views_and_dataset_AUE_25`

#### Scenario: AUE-26 Item views and registry hashes are unchanged
- **WHEN** `materialize` runs and `registry/features.lock` is verified
- **THEN** the item views' online keys are not deleted by the reconcile and the lock check passes
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_erasure_inputs.py` `test_item_views_and_registry_hashes_unchanged_AUE_26`

#### Scenario: AUE-27 A Redis failure during the reconcile fails the run
- **WHEN** Redis errors while deleting stale user keys
- **THEN** `materialize` exits non-zero and does not write the `current` and `meta` pointers
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_erasure_reconcile.py` `test_redis_failure_during_reconcile_fails_run_AUE_27`

#### Scenario: A refused run neither deletes nor renews online keys
- **WHEN** a run is refused for a sharp row drop
- **THEN** no online key is written or deleted, so the keys of the last accepted run expire on their own TTL
- **VERIFIED BY**: `contexts/ai/featurestore/tests/test_refused_run_visibility.py` `test_a_refused_run_publishes_no_file_and_no_online_key`

### Requirement: ai erases the user's chat and counter state

ai SHALL run an erasure addon on its aiokafka stack consuming `identity.events` in group `ai.user-erasure`, acting only on `platform.identity.v1.UserErased`, and SHALL delete `chat:session:<quote(id)>:*` and every key under `QUOTA_REDIS_PREFIX` and `RATE_LIMIT_REDIS_PREFIX:principal` that embeds the principal `user:<id>`. The chat quota writer SHALL key an authenticated principal's counters and idempotency keys by `user:<id>` (`caller_key`), so those keys are among the keys deleted; reservation hashes `QUOTA_REDIS_PREFIX:r:<reservation_id>` are not scanned and SHALL expire by their TTL (seconds to the end of the quota window plus the margin, at most 25 hours with the default window). Offsets SHALL be committed after the deletions. Undecodable records and an empty `user_id` SHALL go to `identity.events.ai.dlq`. A different user's keys, including one whose id has the erased id as a prefix, SHALL NOT be deleted.

#### Scenario: AUE-28 Chat sessions, quota and rate-limit keys are removed
- **WHEN** a `UserErased` for U arrives while Redis holds three chat sessions, a quota counter and a rate-limit counter of U
- **THEN** within 60 s none of those keys exists and the same keys of user V are present
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/erasure/test_erasure_addon.py` `test_aue_28_configured_quota_and_rate_limit_prefixes_are_erased`, `contexts/ai/ai/tests/unit/modules/erasure/test_erasure_consumer.py` `test_aue_28_chat_quota_rate_limit_keys_removed`

#### Scenario: AUE-29 A prefix-sharing id is not matched
- **WHEN** U's id is `abc` and another user has id `abcd` with a chat session
- **THEN** the session of `abcd` is present after U's erasure
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/erasure/test_erasure_consumer.py` `test_aue_29_prefix_sharing_id_is_not_matched`

#### Scenario: AUE-30 Redis failure retries without commit
- **WHEN** Redis is unreachable during the deletion
- **THEN** the offset is not committed and the event is retried by the supervised consumer until it succeeds
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/erasure/test_erasure_consumer.py` `test_aue_30_redis_failure_retries_without_commit`

#### Scenario: AUE-31 Poison record goes to the DLQ
- **WHEN** an undecodable record and a `UserErased` with an empty `user_id` are consumed
- **THEN** both are published to `identity.events.ai.dlq`, no key is deleted and the offsets advance
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/erasure/test_erasure_consumer.py` `test_aue_31_poison_records_go_to_dlq_and_offsets_advance`, `contexts/ai/ai/tests/unit/modules/erasure/test_erasure_addon.py` `test_aue_31_open_consumes_identity_events_and_parks_on_ai_dlq`

#### Scenario: AUE-32 No raw id in logs
- **WHEN** U's erasure is processed with debug logging
- **THEN** the log output contains zero occurrences of U's id
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/erasure/test_erasure_consumer.py` `test_aue_32_erasure_logs_carry_no_raw_id`

#### Scenario: AUE-33 Keys written by the real chat quota writer are removed
- **WHEN** an authenticated user U completes a chat reply through the quota service and a `UserErased` for U is consumed
- **THEN** the counter `quota:c:user:<U>:chat:<window>` and the idempotency key written by that reply no longer exist, and V's counter written the same way is present
- **VERIFIED BY**: ai tests/unit/modules/erasure/test_erasure_consumer.py test_aue_33_real_quota_writer_keys_are_removed

#### Scenario: AUE-34 The chat quota writer keys by the principal key
- **WHEN** an authenticated user with id `u1` completes a chat reply
- **THEN** the quota counter is stored under `user:u1` and no key under the quota prefix embeds the raw id without the `user:` segment
- **VERIFIED BY**: ai tests/unit/modules/chat/test_llm_chat_service.py test_quota_subject_is_caller_key

#### Scenario: AUE-35 A reservation hash is left to its TTL
- **WHEN** a `UserErased` for U is consumed while U holds a live reservation hash `quota:r:<id>`
- **THEN** that hash is not deleted by the consumer and its TTL does not exceed the seconds to the end of the window plus the margin
- **VERIFIED BY**: ai tests/unit/modules/erasure/test_erasure_consumer.py test_aue_35_reservation_hash_expires_by_ttl

#### Scenario: AUE-36 A prefix-sharing quota subject is not matched
- **WHEN** U's id is `abc`, another user has id `abcd` with a quota counter written by the quota service, and U is erased
- **THEN** the counter of `abcd` is present
- **VERIFIED BY**: ai tests/unit/modules/erasure/test_erasure_consumer.py test_aue_36_prefix_sharing_quota_subject_kept

### Requirement: Local stack wires the erasure consumers

The local stack SHALL create the topics `identity.events.analytics.dlq`, `identity.events.recsys.dlq` and `identity.events.ai.dlq` from `infra/compose/topics.txt`, run each consumer with its own group and dead-letter topic, from compose or from the code default, and start the recsys erasure process as a long-running non-root service. With every service up, a `UserErased` on `identity.events` SHALL leave all three DLQs empty.

#### Scenario: AUE-33 End to end across the stores
- **WHEN** a `UserErased` for a seeded user is produced, then one Parquet export cycle and one `materialize` run complete
- **THEN** the warehouse, Parquet files, Redis (recs, nearline, featurestore, chat session) and Qdrant contain zero occurrences of the user id and the three DLQ topics have zero records
- **VERIFIED BY**: `contexts/ai/ai/tests/unit/modules/erasure/test_erasure_consumer.py` `test_the_erasure_that_identity_produces_removes_the_keys_of_that_user`; `contexts/analytics/analytics/internal/app/erasure_kafka_test.go` `TestErasureConsumerPurgesUserAndCommitsAfterPurge`; `contexts/analytics/analytics/internal/events/erasure_test.go` `TestErasureHandlerPurgesUser`; `contexts/analytics/analytics/internal/export/export_test.go` `TestExportErasedUserAbsentFromAllSevenFilesAfterOneCycle`; `contexts/ai/recsys/tests/test_erasure_stores.py` `test_erasing_a_user_leaves_every_other_user_in_the_real_stores`; `contexts/ai/featurestore/tests/test_erasure_reconcile.py` `test_erased_user_disappears_from_online_store_AUE_24`

#### Scenario: AUE-34 A missing DLQ topic stops the consumer
- **WHEN** a consumer starts and its DLQ topic is absent
- **THEN** the topic-init job has created it before the consumer service becomes healthy, otherwise the service exits non-zero or commits no offset until the topic exists, so no record is lost without a DLQ
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_erasure_compose.py` `test_aue33_topic_init_creates_the_three_dlq_topics`; `contexts/ai/recsys/tests/test_erasure_compose.py` `test_aue34_consumers_wait_for_topic_init`; `contexts/ai/recsys/tests/test_erasure_compose.py` `test_aue34_recsys_erasure_waits_for_topic_init_and_is_non_root`; `contexts/ai/recsys/tests/test_erasure_stores.py` `test_aue34_a_poison_record_without_a_dlq_topic_stops_the_process_and_is_replayed`; `contexts/ai/ai/tests/integration/test_erasure_missing_dlq.py` `test_aue34_a_poison_record_without_a_dlq_topic_is_never_committed`; `contexts/analytics/analytics/internal/app/erasure_missing_dlq_test.go` `TestErasureConsumerPassesNoRecordWhileItsDLQTopicIsMissing`

### Requirement: recsys remembers erased users and skips their late events

Before it deletes any key, the erasure consumer SHALL add the lowercase hex HMAC-SHA256 of the user id to the Redis set `recs:erased_users`, which has no expiry, and SHALL NOT store or log the raw id for it. The key SHALL come from `ERASURE_TOMBSTONE_SECRET`, the same for the erasure and the nearline consumer; both SHALL refuse to start when it is empty, or unset with `ENV` staging or prod. The nearline consumer SHALL write nothing for an event whose user is remembered, SHALL count it as `erased_user` and SHALL commit its offset. The look-up SHALL be watched together with the write of the event, so that an erasure in between makes the write start again.

#### Scenario: AUE-52 A late tracking event of an erased user writes nothing
- **WHEN** a consented tracking event of a user arrives after the `UserErased` of that user
- **THEN** no Redis key is written, the offset is committed, the counter `erased_user` is 1 and the log contains neither the user id nor its hash
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_late_events.py` `test_a_late_event_of_an_erased_user_writes_nothing_and_is_committed`

#### Scenario: AUE-53 Events of other users in the same batch are applied
- **WHEN** the event of an erased user stands between two events of another user
- **THEN** both events of the other user are applied
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_late_events.py` `test_events_of_other_users_in_the_same_batch_are_applied`

#### Scenario: AUE-54 An erasure during the write of an event wins
- **WHEN** the erasure runs between the look-up and the write of an event of the same user
- **THEN** after both, Redis holds only `recs:erased_users`
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_late_events.py` `test_an_erasure_during_the_write_of_an_event_wins_on_a_real_redis`

#### Scenario: AUE-55 An erased user is remembered by a keyed hash only
- **WHEN** a user is erased three times, or Redis fails while the keys are deleted
- **THEN** `recs:erased_users` holds one member, the HMAC of the id, and has no TTL
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_late_events.py` `test_an_erased_user_is_remembered_once_by_keyed_hash_without_expiry`, `contexts/ai/recsys/tests/test_late_events.py` `test_the_user_is_remembered_before_the_keys_are_deleted`

#### Scenario: AUE-56 The key of the hash is required
- **WHEN** a consumer starts with an empty `ERASURE_TOMBSTONE_SECRET`, or without it and `ENV` staging or prod
- **THEN** it stops with an error that names the variable
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_late_events.py` `test_the_secret_is_never_empty_and_never_the_local_value_in_a_strict_env`

### Requirement: A publish leaves out erased users

A publish SHALL look every user of the generation up in `recs:erased_users` before it writes and SHALL write no list and no vector of a remembered user. After its last write of user data and before it moves `recs:v1:serving` it SHALL look them up again and SHALL delete the lists and vectors of the users erased meanwhile. The batch job SHALL use the same `ERASURE_TOMBSTONE_SECRET` as the consumers and SHALL refuse to train when it is empty, or unset with `ENV` staging or prod.

#### Scenario: AUE-58 A user erased between the read and the switch is not published
- **WHEN** a user is erased after the job read its dataset: before the publish, before the lists, before the vectors or before the compatibility keys are written
- **THEN** the generation serves with the other users, and no Redis key and no Qdrant point of the erased user exists
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_publish_erased.py` `test_a_user_erased_between_the_read_and_the_switch_is_not_published`

#### Scenario: AUE-59 A training run needs the key of the hash
- **WHEN** the job starts with `ENV` prod and no `ERASURE_TOMBSTONE_SECRET`
- **THEN** it stops with a configuration error that names the variable
- **VERIFIED BY**: `contexts/ai/recsys/tests/test_publish_erased.py` `test_a_training_run_needs_the_secret_of_the_consumers`
