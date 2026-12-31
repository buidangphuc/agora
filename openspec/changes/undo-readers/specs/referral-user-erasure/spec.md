## MODIFIED Requirements

### Requirement: referral remembers erased users and skips their late events

The erasure SHALL store the lowercase hex HMAC-SHA256 of the user id in `referral_erased_users`, in the erasure transaction and without expiry, and SHALL NOT store or log the raw id for it. The key SHALL come from `ERASURE_TOMBSTONE_SECRET`, which SHALL NOT be empty and SHALL be required when `ENV` is staging or prod. A `UserRegistered` or `OrderCompleted` whose user is remembered SHALL store and publish nothing, so no reward for its referrer either, SHALL be logged without the user and SHALL count as handled. An `OrderReturnsClosed` names no user and SHALL still end or free the reward of the referrer. The look-up and the writes of an event SHALL run in one transaction under a lock per user that excludes the erasure of the same user.

#### Scenario: REF-12 Late events of an erased user store nothing
- **WHEN** a `UserRegistered` or an `OrderCompleted` of a user arrives after the `UserErased` of that user, and the same events of another invitee follow
- **THEN** no registration, first-order row, referral, reward or outbox row is added for the erased user, no event is dead-lettered, and the other invitee is attributed and rewarded
- **VERIFIED BY**: `contexts/growth/referral/internal/store/late_events_test.go` `TestLateEventsOfAnErasedUserStoreNothing`, `contexts/growth/referral/internal/app/late_events_test.go` `TestAppSkipsTheLateRegistrationOfAnErasedUserAndGoesOn`

#### Scenario: REF-13 An event and the erasure of the same user overlap
- **WHEN** a `UserRegistered` or an `OrderCompleted` is handled while the erasure of that user is not committed, or the erasure starts while the event is not committed
- **THEN** the later one waits for the earlier one, and in the end no registration, first-order or code row of the user exists
- **VERIFIED BY**: `contexts/growth/referral/internal/store/late_events_pg_test.go` `TestALateEventDuringTheErasureStoresNothing`, `contexts/growth/referral/internal/store/late_events_pg_test.go` `TestAnErasureDuringAnEventRemovesWhatTheEventStored`

#### Scenario: REF-14 An erased user is remembered by a keyed hash only
- **WHEN** a user is erased twice and the processed-event purge runs 20 years later
- **THEN** `referral_erased_users` holds one unchanged row with the HMAC of the id and no raw id
- **VERIFIED BY**: `contexts/growth/referral/internal/store/late_events_pg_test.go` `TestAnErasedUserIsRememberedByKeyedHashWithoutExpiry`

#### Scenario: REF-15 A failed erasure remembers nobody
- **WHEN** the erasure transaction fails after the user was remembered
- **THEN** `referral_erased_users` has no row for the user
- **VERIFIED BY**: `contexts/growth/referral/internal/store/late_events_pg_test.go` `TestAFailedErasureRemembersNobody`

#### Scenario: REF-16 A skipped event is logged without the user
- **WHEN** a late `UserRegistered` and a late `OrderCompleted` of an erased user are consumed
- **THEN** both handlers succeed and the log names the event types and contains no user id
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer/late_events_test.go` `TestLateEventsOfAnErasedUserAreSkippedAndLoggedWithoutTheUser`

#### Scenario: REF-17 The key of the hash is required
- **WHEN** `referral` starts with an empty `ERASURE_TOMBSTONE_SECRET`, or without it and `ENV` staging or prod
- **THEN** loading the settings fails and names the variable
- **VERIFIED BY**: `contexts/growth/referral/internal/config/tombstone_secret_test.go` `TestEmptyTombstoneSecretIsRefused`, `contexts/growth/referral/internal/config/tombstone_secret_test.go` `TestTombstoneSecretIsDeclaredAndOptionalOnlyLocally`
