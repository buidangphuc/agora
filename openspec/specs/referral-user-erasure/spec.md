# referral-user-erasure Specification

## Purpose
Deletes the referral identity of an erased user from `referral`.

## Requirements

### Requirement: referral deletes a user's referral identity on UserErased

On `identity.events/UserErased` `referral` SHALL, in one transaction and keyed only by the event's `user_id`,
delete the user's rows in `referral_codes`, `referral_accounts` and `referral_buyer_orders`. It SHALL keep
`referrals` rows (referrer id, referee id, code, status) and the `referral_rewards` ledger with ids and amounts, except that, in the same transaction and before the code row is deleted, it SHALL set every `PENDING` or `HELD` reward of the user as referrer to `VOID` (the existing terminal status; the reward's referral keeps its status), so no `PENDING` or `HELD` reward ever exists without its referrer's code row. `RELEASED` and `VOID` rewards keep their status and amount. The same transaction SHALL clear `seller_id` of the rewards for orders in the user's shop and `resolved_by` of the rewards that the user decided as an admin, and an `OrderCompleted` of a remembered seller SHALL store the reward without the seller. It
SHALL consume with its own consumer group (separate from the existing identity and order consumers) and DLQ
`identity.events.referral.dlq`, SHALL be idempotent by user id, and SHALL ignore every other event type.

#### Scenario: REF-1 Code, account and first-order rows are deleted and the ledger is kept
- **GIVEN** user U has a referral code, a `referral_accounts` row, a `referral_buyer_orders` row, 2 referral attributions as referrer and 3 reward rows totalling 150 coins, one `PENDING`, one `RELEASED` and one `VOID`
- **WHEN** a `UserErased` event for U is consumed
- **THEN** U's code, account and first-order rows are gone, the 2 attributions are unchanged, the `PENDING` reward is `VOID`, the other two rewards keep their status, and all 3 reward rows keep their ids and amounts
- **VERIFIED BY**: contexts/growth/referral/internal/store TestEraseUserVoidsPendingRewardsAndKeepsLedger

#### Scenario: REF-2 A deleted code no longer resolves
- **GIVEN** U's referral code was `ABC123` before erasure
- **WHEN** a new user registers with code `ABC123` after U's erasure is consumed
- **THEN** the referral is not attributed to U and no `referrals` row is added for that code
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer/event_contract_test.go` `TestTheErasureThatIdentityProducesEndsTheCodeOfThatUser`; `contexts/growth/referral/internal/store/erasure_test.go` `TestEraseUserCodeNoLongerResolves`

#### Scenario: REF-3 Another user's referral data is untouched
- **GIVEN** user W has a referral code, account row and first-order row
- **WHEN** a `UserErased` event for U is consumed
- **THEN** W's three rows are unchanged
- **VERIFIED BY**: contexts/growth/referral/internal/store TestEraseUser

#### Scenario: REF-4 A redelivered event changes nothing
- **GIVEN** a `UserErased` event for U was consumed
- **WHEN** the same event, and then a second event with a new event id for U, are consumed
- **THEN** both complete without error, no row differs from after the first handling, and the DLQ stays empty
- **VERIFIED BY**: contexts/growth/referral/internal/store TestEraseUserIdempotent

#### Scenario: REF-5 A user with no referral data is a no-op
- **WHEN** a `UserErased` event for a user with no referral rows is consumed
- **THEN** the handler completes OK and no row changes
- **VERIFIED BY**: contexts/growth/referral/internal/store TestEraseUser

#### Scenario: REF-6 A malformed event is parked, not applied
- **WHEN** a `UserErased` event with an empty `user_id`, or an envelope that does not decode, is consumed
- **THEN** no row changes and the record is written to `identity.events.referral.dlq`
- **VERIFIED BY**: contexts/growth/referral/internal/consumer TestErasureConsumerParksMalformed

#### Scenario: REF-7 A store error is retried and leaves no partial erasure
- **GIVEN** the referral database fails after the code delete but before the commit
- **WHEN** a `UserErased` event for U is consumed
- **THEN** the transaction rolls back (code still present), the record is retried, and after recovery all three rows are deleted and the DLQ is empty
- **VERIFIED BY**: contexts/growth/referral/internal/store TestEraseUserRollsBack

#### Scenario: REF-8 The existing consumers ignore the new event
- **WHEN** a `UserErased` event reaches the existing `UserRegistered` identity consumer group
- **THEN** it is skipped without error and without writing a `referral_accounts` row
- **VERIFIED BY**: contexts/growth/referral/internal/consumer TestIdentityConsumerSkipsUserErased

#### Scenario: REF-9 The void and the code delete are one transaction
- **GIVEN** U has a `PENDING` reward and the referral database fails after the reward is voided but before the commit
- **WHEN** a `UserErased` event for U is consumed
- **THEN** the transaction rolls back (reward still `PENDING`, code still present), and after recovery the reward is `VOID` and the code is gone
- **VERIFIED BY**: contexts/growth/referral/internal/store TestEraseUserVoidRollsBackWithCodeDelete

#### Scenario: REF-10 A released reward is never changed by erasure
- **GIVEN** U has one `RELEASED` reward of 50 coins and no `PENDING` reward
- **WHEN** a `UserErased` event for U is consumed
- **THEN** the reward stays `RELEASED` with the same amount and `released_at`
- **VERIFIED BY**: contexts/growth/referral/internal/store TestEraseUserKeepsReleasedReward

#### Scenario: REF-11 Another referrer's pending reward is untouched
- **GIVEN** user W has a `PENDING` reward
- **WHEN** a `UserErased` event for U is consumed
- **THEN** W's reward is still `PENDING`
- **VERIFIED BY**: contexts/growth/referral/internal/store TestEraseUserLeavesOtherPendingRewards

#### Scenario: REF-21 A held reward of an erased inviter ends
- **GIVEN** U has a `HELD` reward and user W has another one
- **WHEN** a `UserErased` event for U is consumed
- **THEN** the reward of U is `VOID` and the reward of W is still `HELD`
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_test.go` `TestErasureEndsTheHeldRewardsOfTheInviter`

#### Scenario: REF-22 An erased seller or admin leaves no id in the rewards of others
- **WHEN** the seller of a rewarded order and the admin who decided on the reward are erased, and an order of that seller completes afterwards
- **THEN** no reward holds the id of the seller or of the admin, and every reward keeps its status and amount
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_pg_test.go` `TestErasureClearsTheSellerAndTheAdminOfAReward`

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

### Requirement: The erasure removes the share links to the shop of the user

The erasure SHALL delete, in its transaction, every `share_links` row of the kind `shop` or `seller` whose target is the erased user, whoever made it. Links to other targets SHALL stay.

#### Scenario: REF-23 A link of another person to the shop of an erased seller ends
- **GIVEN** user W and a visitor each shared the shop of seller U, and W also shared the shop of another seller and a listing
- **WHEN** the `UserErased` of U is applied
- **THEN** the links to the shop of U are not found any more, no share link holds the id of U, and the other two links still resolve
- **VERIFIED BY**: `contexts/growth/referral/internal/store/sharelink_erasure_pg_test.go` `TestErasureDeletesTheLinksToTheShopOfTheUser`
