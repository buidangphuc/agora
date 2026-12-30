## ADDED Requirements

### Requirement: A released referral reward notifies the inviter

`notification` SHALL consume `referral.events` with its own group `notification.referral` and the dead-letter topic `referral.events.notification.dlq`. For `ReferralRewardReleased` it SHALL store one notification of the type PROMOTION for the inviter, in the transaction that records the event, with the amount in xu and the link `/account/referral`, unless the inviter switched that type off. It SHALL ignore `ReferralAttributed`, `ReferralRejected` and every other type. The text SHALL NOT name the invited account. A held reward SHALL send nothing, because it publishes no event.

#### Scenario: Referral reward: The inviter hears about a reward once
- **WHEN** a `ReferralRewardReleased` of 10000 xu is delivered twice
- **THEN** the inviter has one unread notification that names `10.000 xu`, links to `/account/referral` and does not name the invited account
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/referral_test.go` `TestAReleasedRewardNotifiesTheInviterOnce`

#### Scenario: Referral reward: Verdicts are ignored
- **WHEN** `ReferralAttributed` and `ReferralRejected` arrive
- **THEN** the handler succeeds and no notification is stored
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/referral_test.go` `TestVerdictsOfReferralsAreIgnored`

#### Scenario: Referral reward: A malformed event is refused for good
- **WHEN** a `ReferralRewardReleased` has an undecodable payload, no event id, no inviter or no amount
- **THEN** the handler returns a permanent error and stores nothing
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/referral_test.go` `TestAMalformedRewardEventIsPermanent`

#### Scenario: Referral reward: The type can be switched off
- **WHEN** the inviter switched promotion notifications off and a reward is released
- **THEN** no notification is stored
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/referral_test.go` `TestARewardRespectsThePreferences`
