## ADDED Requirements

### Requirement: referral remembers erased users and skips their late events

The erasure SHALL store the lowercase hex HMAC-SHA256 of the user id in `referral_erased_users`, in the erasure transaction and without expiry, and SHALL NOT store or log the raw id for it. The key SHALL come from `ERASURE_TOMBSTONE_SECRET`, which SHALL NOT be empty and SHALL be required when `ENV` is staging or prod. A `UserRegistered` or `OrderCompleted` whose user is remembered SHALL store and publish nothing, so no reward for its referrer either, SHALL be logged without the user and SHALL count as handled. A `ReturnRequested` SHALL still void the reward of the referrer. The look-up and the writes of an event SHALL run in one transaction under a lock per user that excludes the erasure of the same user.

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

### Requirement: referral stores nothing for an erased caller

`CreateReferralCode`, `GetMyReferral`, `RedeemReferral` and `CreateShareLink` SHALL look their caller up under the lock per user that the erasure takes, in the transaction of the write, and SHALL store nothing when the caller is remembered as erased. The caller SHALL get `NOT_FOUND` with the message `user not found`, as from `identity`. An anonymous `CreateShareLink` SHALL NOT be affected.

#### Scenario: REF-18 A call with the token of an erased user is not found
- **WHEN** an erased user, whose access token is still valid, creates or reads the own referral code, redeems a code or creates a share link
- **THEN** each call returns `NOT_FOUND` with `user not found` and no row holds the user id
- **VERIFIED BY**: `contexts/growth/referral/internal/app/erased_calls_test.go` `TestCallsWithTheTokenOfAnErasedUserAreNotFoundAndStoreNothing`

#### Scenario: REF-19 A call and the erasure of its user overlap
- **WHEN** a referral code, a redemption or a share link is stored while the erasure of that user is not committed
- **THEN** the call waits, is refused as erased and stores nothing, and the same call of another user succeeds
- **VERIFIED BY**: `contexts/growth/referral/internal/store/erased_calls_pg_test.go` `TestACallDuringTheErasureOfItsUserStoresNothing`, `contexts/growth/referral/internal/store/erased_calls_pg_test.go` `TestTheCallsWorkForAUserWhoIsNotErased`

#### Scenario: REF-20 An anonymous share link needs no user
- **WHEN** a caller without a principal creates a share link after a user was erased
- **THEN** the link is stored without a creator
- **VERIFIED BY**: `contexts/growth/referral/internal/store/erased_calls_pg_test.go` `TestAnAnonymousShareLinkNeedsNoUser`
