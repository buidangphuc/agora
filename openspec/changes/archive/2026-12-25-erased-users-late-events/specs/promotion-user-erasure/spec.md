## ADDED Requirements

### Requirement: promotion remembers erased users and skips their late events

The erasure SHALL store the lowercase hex HMAC-SHA256 of the user id in `promotion_erased_users`, in the erasure transaction and without expiry, and SHALL NOT store or log the raw id for it. The key SHALL come from `ERASURE_TOMBSTONE_SECRET`, which SHALL NOT be empty and SHALL be required when `ENV` is staging or prod. A `UserRegistered`, `ReferralAttributed` or `ReferralRejected` whose user is remembered SHALL store nothing and issue no voucher, SHALL be logged without the user and SHALL count as handled. The look-up and the writes of an event SHALL run in one transaction under a lock per user that excludes the erasure of the same user. An erasure that overlaps a verdict sweep SHALL leave no usable voucher.

#### Scenario: PRO-10 Late events of an erased user create nothing
- **WHEN** a `UserRegistered` or a referral verdict of a user arrives after the `UserErased` of that user, and a `UserRegistered` of another user follows
- **THEN** the erased user has no usable voucher and no state row, also after the verdict timeout, no event is dead-lettered, and the other user gets the voucher
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/late_events_pg_test.go` `TestLateEventsOfAnErasedUserCreateNothing`, `contexts/growth/promotion/internal/app/late_events_test.go` `TestAppSkipsTheLateRegistrationOfAnErasedUserAndGoesOn`

#### Scenario: PRO-11 An event and the erasure of the same user overlap
- **WHEN** a `UserRegistered` or a verdict is handled while the erasure of that user is not committed, or the erasure starts while the event is not committed
- **THEN** the later one waits for the earlier one, and in the end the user has no usable voucher and no state row
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/late_events_pg_test.go` `TestALateEventDuringTheErasureCreatesNothing`, `contexts/growth/promotion/internal/consumer/late_events_pg_test.go` `TestAnErasureDuringAnEventRemovesWhatTheEventStored`

#### Scenario: PRO-12 An erasure during the verdict sweep leaves no usable voucher
- **WHEN** the verdict sweep has issued a voucher that is not committed and the erasure of that user starts
- **THEN** the voucher is inactive and the state row is gone after both, and the other users of the sweep keep their vouchers
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/late_events_pg_test.go` `TestAnErasureDuringTheVerdictSweepLeavesNoUsableVoucher`

#### Scenario: PRO-13 An erased user is remembered by a keyed hash only
- **WHEN** a user is erased three times and the bookkeeping purge runs 20 years later
- **THEN** `promotion_erased_users` holds one unchanged row with the HMAC of the id and no raw id
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/late_events_pg_test.go` `TestAnErasedUserIsRememberedByKeyedHashWithoutExpiry`

#### Scenario: PRO-14 A failed erasure remembers nobody
- **WHEN** the erasure transaction fails after the user was remembered
- **THEN** `promotion_erased_users` has no row for the user and the event is retried
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/late_events_pg_test.go` `TestAFailedErasureRemembersNobody`

#### Scenario: PRO-15 A skipped event is logged without the user
- **WHEN** a late event of an erased user is skipped
- **THEN** the log names the event type and contains neither the user id nor its hash
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/late_events_pg_test.go` `TestASkippedEventIsLoggedWithoutTheUser`

#### Scenario: PRO-16 The key of the hash is required
- **WHEN** `promotion` starts with an empty `ERASURE_TOMBSTONE_SECRET`, or without it and `ENV` staging or prod
- **THEN** loading the settings fails and names the variable
- **VERIFIED BY**: `contexts/growth/promotion/internal/config/erasure_secret_test.go` `TestEmptyTombstoneSecretIsRefused`, `contexts/growth/promotion/internal/config/erasure_secret_test.go` `TestStrictEnvRequiresTombstoneSecret`

### Requirement: promotion stores nothing for an erased caller

`CreateVoucher`, `ValidateAndReserve` (for its buyer), `CreateCampaign`, `Subscribe` and `CreateAdCampaign` SHALL look the user whose id they would store up under the lock per user that the erasure takes, in the transaction of the write, and SHALL store nothing when the user is remembered as erased. The caller SHALL get `NOT_FOUND` with the message `user not found`, as from `identity`. The renewal sweep SHALL pass over a seller who was erased meanwhile without an error and without a charge.

#### Scenario: PRO-17 A call with the token of an erased user is not found
- **WHEN** an erased user, whose access token is still valid, creates a shop voucher, a flash sale or an ad campaign or subscribes to a plan, or `order` reserves a voucher for that user
- **THEN** each call returns `NOT_FOUND` with `user not found` and no row holds the user id
- **VERIFIED BY**: `contexts/growth/promotion/internal/app/erased_calls_test.go` `TestCallsWithTheTokenOfAnErasedUserAreNotFoundAndStoreNothing`

#### Scenario: PRO-18 A call and the erasure of its user overlap
- **WHEN** one of these calls runs while the erasure of its user is not committed
- **THEN** the call waits, is refused as erased and stores nothing, and the same call of another user succeeds
- **VERIFIED BY**: `contexts/growth/promotion/internal/store/erased_calls_pg_test.go` `TestACallDuringTheErasureOfItsUserStoresNothing`, `contexts/growth/promotion/internal/store/erased_calls_pg_test.go` `TestTheCallsWorkForAUserWhoIsNotErased`

#### Scenario: PRO-19 The renewal sweep passes over an erased seller
- **WHEN** a seller is erased after the renewal sweep selected the subscription
- **THEN** the sweep reports no error for that seller
- **VERIFIED BY**: `contexts/growth/promotion/internal/consumer/renewal_erased_test.go` `TestTheRenewalSweepGoesOnWhenASellerWasErasedMeanwhile`
