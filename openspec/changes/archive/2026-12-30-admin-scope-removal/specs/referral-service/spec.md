## MODIFIED Requirements

### Requirement: An admin resolves held rewards

`ReferralService` SHALL offer `ListHeldRewards(status, page)`, which lists the rewards that were held, newest first, with the inviter, the invited account, the order, the shop, the total of the order, the signals and the decision, and `ResolveHeldReward(reward_id, resolution, note)`. The first SHALL need `referral.view` and the second `referral.decide` of a user principal: a caller without a principal SHALL get `UNAUTHENTICATED` and any other caller `PERMISSION_DENIED`. An unspecified status SHALL mean `HELD`. A resolve SHALL need the resolution `RELEASE` or `VOID` and a note of 1 to 500 characters, else `INVALID_ARGUMENT`. It SHALL write the audit event `referral.reward_resolve` first and SHALL change nothing and answer `UNAVAILABLE` when that fails. It SHALL change the reward only from `HELD`, else `FAILED_PRECONDITION`, and SHALL store the decision, the admin, the time and the note. `RELEASE` SHALL set the reward back to `PENDING`; the sweep SHALL then release it under both caps without computing the signals. `VOID` SHALL end the reward and SHALL leave the referral `QUALIFIED`, so that a later order earns nothing. The service SHALL refuse to start without `UPSTREAM_AUDIT_ADDR`.

#### Scenario: Referral review: Only an admin lists and resolves
- **WHEN** a caller without a principal, a buyer and an admin call both RPCs
- **THEN** the first gets `UNAUTHENTICATED`, the second `PERMISSION_DENIED`, nothing changes for either, and the admin succeeds
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/review_test.go` `TestOnlyAnAdminListsAndResolvesHeldRewards`

#### Scenario: Referral review: The queue shows the signals and the decision
- **WHEN** an admin lists held rewards page by page, and lists the voided ones after a decision
- **THEN** each page holds the next rewards with their signals, order and shop, and the voided reward carries the decision, the admin and the note
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/review_test.go` `TestTheQueueShowsTheSignalsAndTheDecision`

#### Scenario: Referral review: A decision is audited first
- **WHEN** an admin resolves a held reward while audit answers, and another one while audit is down
- **THEN** the first writes one event `referral.reward_resolve` before the change, and the second answers `UNAVAILABLE` and leaves the reward `HELD`
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/review_test.go` `TestADecisionIsAuditedFirst`

#### Scenario: Referral review: An invalid decision is refused
- **WHEN** an admin resolves without a resolution, without a note, with a note of 501 characters, an unknown reward, or a reward that is not held
- **THEN** the answers are `INVALID_ARGUMENT` for the first three, `NOT_FOUND` and `FAILED_PRECONDITION`, and no audit event is written
- **VERIFIED BY**: `contexts/growth/referral/internal/rpc/review_test.go` `TestAnInvalidDecisionIsRefused`

#### Scenario: Referral review: A released decision keeps the caps
- **WHEN** an admin releases a held reward whose inviter is at the daily cap, and the sweep runs on that day and on the next
- **THEN** the reward stays `PENDING` on that day, is `RELEASED` on the next with one event, and the signals do not hold it again
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_test.go` `TestAReleasedDecisionKeepsTheCapsAndSkipsTheSignals`

#### Scenario: Referral review: A voided reward is not earned again
- **WHEN** an admin voids a held reward and the invitee completes another order
- **THEN** no new reward exists and the referral is still `QUALIFIED`
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_test.go` `TestAVoidedRewardIsNotEarnedAgain`

#### Scenario: Referral review: Two admins decide at the same time
- **WHEN** two admins resolve one held reward at the same time with different decisions
- **THEN** one succeeds, the other is refused as not held, and the stored decision is the one of the first
- **VERIFIED BY**: `contexts/growth/referral/internal/store/held_rewards_pg_test.go` `TestTwoDecisionsGiveOneState`

#### Scenario: Referral review: An admin stops a self-made reward end to end
- **WHEN** a seller invites a buyer who buys first in the shop of the seller, the return window ends, and an admin voids the held reward through the gateway
- **THEN** the seller sees the reward as held and then no reward, no `ReferralRewardReleased` is published for it, and the audit log has one `referral.reward_resolve` of the admin
- **VERIFIED BY**: `contexts/growth/referral/internal/consumer/event_contract_test.go` `TestTheCompletedOrderThatOrderProducesIsHeldInTheInvitersOwnShop`; `contexts/growth/referral/internal/store/held_rewards_test.go` `TestAFirstOrderInTheInvitersShopIsHeld`; `contexts/growth/referral/internal/store/held_rewards_test.go` `TestAVoidedRewardLeavesTheInviterNothing`; `contexts/growth/referral/internal/app/reward_review_test.go` `TestAppAuditsTheVoidOfAHeldReward`

#### Scenario: Referral review: The service needs the audit address
- **WHEN** `referral` starts without `UPSTREAM_AUDIT_ADDR`
- **THEN** loading the settings fails and names the variable
- **VERIFIED BY**: `contexts/growth/referral/internal/config/hold_settings_test.go` `TestTheAuditAddressIsRequired`
