## MODIFIED Requirements

### Requirement: team-ai erases the user's chat and counter state

team-ai SHALL run an erasure addon on its aiokafka stack consuming `identity.events` in group `team-ai.user-erasure`, acting only on `platform.identity.v1.UserErased`, and SHALL delete `chat:session:<quote(id)>:*` and every key under `QUOTA_REDIS_PREFIX` and `RATE_LIMIT_REDIS_PREFIX:principal` that embeds the principal `user:<id>`. The chat quota writer SHALL key an authenticated principal's counters and idempotency keys by `user:<id>` (`caller_key`), so those keys are among the keys deleted; reservation hashes `QUOTA_REDIS_PREFIX:r:<reservation_id>` are not scanned and SHALL expire by their TTL (seconds to the end of the quota window plus the margin, at most 25 hours with the default window). Offsets SHALL be committed after the deletions. Undecodable records and an empty `user_id` SHALL go to `identity.events.team-ai.dlq`. A different user's keys, including one whose id has the erased id as a prefix, SHALL NOT be deleted.

#### Scenario: AUE-28 Chat sessions, quota and rate-limit keys are removed
- **WHEN** a `UserErased` for U arrives while Redis holds three chat sessions, a quota counter and a rate-limit counter of U
- **THEN** within 60 s none of those keys exists and the same keys of user V are present
- **VERIFIED BY**: `team-ai/tests/unit/modules/erasure/test_erasure_addon.py` `test_aue_28_configured_quota_and_rate_limit_prefixes_are_erased`, `team-ai/tests/unit/modules/erasure/test_erasure_consumer.py` `test_aue_28_chat_quota_rate_limit_keys_removed`

#### Scenario: AUE-29 A prefix-sharing id is not matched
- **WHEN** U's id is `abc` and another user has id `abcd` with a chat session
- **THEN** the session of `abcd` is present after U's erasure
- **VERIFIED BY**: `team-ai/tests/unit/modules/erasure/test_erasure_consumer.py` `test_aue_29_prefix_sharing_id_is_not_matched`

#### Scenario: AUE-30 Redis failure retries without commit
- **WHEN** Redis is unreachable during the deletion
- **THEN** the offset is not committed and the event is retried by the supervised consumer until it succeeds
- **VERIFIED BY**: `team-ai/tests/unit/modules/erasure/test_erasure_consumer.py` `test_aue_30_redis_failure_retries_without_commit`

#### Scenario: AUE-31 Poison record goes to the DLQ
- **WHEN** an undecodable record and a `UserErased` with an empty `user_id` are consumed
- **THEN** both are published to `identity.events.team-ai.dlq`, no key is deleted and the offsets advance
- **VERIFIED BY**: `team-ai/tests/unit/modules/erasure/test_erasure_consumer.py` `test_aue_31_poison_records_go_to_dlq_and_offsets_advance`, `team-ai/tests/unit/modules/erasure/test_erasure_addon.py` `test_aue_31_open_consumes_identity_events_and_parks_on_team_ai_dlq`

#### Scenario: AUE-32 No raw id in logs
- **WHEN** U's erasure is processed with debug logging
- **THEN** the log output contains zero occurrences of U's id
- **VERIFIED BY**: `team-ai/tests/unit/modules/erasure/test_erasure_consumer.py` `test_aue_32_erasure_logs_carry_no_raw_id`

#### Scenario: AUE-33 Keys written by the real chat quota writer are removed
- **WHEN** an authenticated user U completes a chat reply through the quota service and a `UserErased` for U is consumed
- **THEN** the counter `quota:c:user:<U>:chat:<window>` and the idempotency key written by that reply no longer exist, and V's counter written the same way is present
- **VERIFIED BY**: team-ai tests/unit/modules/erasure/test_erasure_consumer.py test_aue_33_real_quota_writer_keys_are_removed

#### Scenario: AUE-34 The chat quota writer keys by the principal key
- **WHEN** an authenticated user with id `u1` completes a chat reply
- **THEN** the quota counter is stored under `user:u1` and no key under the quota prefix embeds the raw id without the `user:` segment
- **VERIFIED BY**: team-ai tests/unit/modules/chat/test_llm_chat_service.py test_quota_subject_is_caller_key

#### Scenario: AUE-35 A reservation hash is left to its TTL
- **WHEN** a `UserErased` for U is consumed while U holds a live reservation hash `quota:r:<id>`
- **THEN** that hash is not deleted by the consumer and its TTL does not exceed the seconds to the end of the window plus the margin
- **VERIFIED BY**: team-ai tests/unit/modules/erasure/test_erasure_consumer.py test_aue_35_reservation_hash_expires_by_ttl

#### Scenario: AUE-36 A prefix-sharing quota subject is not matched
- **WHEN** U's id is `abc`, another user has id `abcd` with a quota counter written by the quota service, and U is erased
- **THEN** the counter of `abcd` is present
- **VERIFIED BY**: team-ai tests/unit/modules/erasure/test_erasure_consumer.py test_aue_36_prefix_sharing_quota_subject_kept
