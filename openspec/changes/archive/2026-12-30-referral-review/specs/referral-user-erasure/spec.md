## MODIFIED Requirements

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
