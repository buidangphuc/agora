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
