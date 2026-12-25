## ADDED Requirements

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

## MODIFIED Requirements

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
