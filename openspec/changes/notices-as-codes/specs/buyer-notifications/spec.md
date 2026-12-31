## MODIFIED Requirements

### Requirement: Chat notifications name the sender

A chat notification SHALL carry the name of the sender in `params.sender_name`: the name of the shop from `shop` when the sender is the
thread's seller, otherwise the user's display name from `identity`. WHEN there is no shop or no
answer for the seller, or the lookup of a buyer fails or returns nothing, `sender_name` SHALL be unset, and the
person behind a shop SHALL NOT be named. The notification SHALL still be created in every case.

#### Scenario: A seller reply names the shop
- **WHEN** a seller whose shop is named "Nhà Sách An Nhiên" replies in a thread
- **THEN** the buyer's chat notification has `sender_name` "Nhà Sách An Nhiên"
- **VERIFIED BY**: `contexts/messaging/notification/internal/names/names_test.go` `TestResolve_SellerGetsShopName`, `TestResolverSendsReadOnlyServicePrincipal`; `contexts/messaging/notification/internal/events/chat_test.go` `TestChat_TitleUsesResolvedName`, `TestChat_LookupFailureStillNotifies`

#### Scenario: Name lookup failure still notifies
- **WHEN** the name lookup fails
- **THEN** the chat notification is created without `sender_name`
- **VERIFIED BY**: `contexts/messaging/notification/internal/names/names_test.go` `TestResolve_LookupFailureYieldsNoPersonalName`; `contexts/messaging/notification/internal/events/chat_test.go` `TestChat_LookupFailureStillNotifies`

### Requirement: A chat message notifies the other participant

When a message is sent in a chat thread, `notification` SHALL create one
`NOTIFICATION_TYPE_CHAT` notification for the thread participant who did not send it,
linking to that thread (`/chat/<thread_id>`), with the code `NOTIFICATION_CODE_CHAT_MESSAGE_RECIPIENT`, the name of the
sender in `params.sender_name` when it is known and the first 120 characters of the message in `params.message_excerpt`. The sender SHALL NOT be notified of their own
message. A redelivered event SHALL NOT create a second notification. The notification
SHALL be skipped when the recipient has disabled `NOTIFICATION_TYPE_CHAT` in their
notification preferences.

#### Scenario: Seller reply notifies the buyer

- **WHEN** a buyer asks a question in a thread and the seller replies
- **THEN** within 30 s the buyer's `ListNotifications` contains one `NOTIFICATION_TYPE_CHAT`
  notification linking to that thread, and the seller has none for their own reply
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/chat_test.go` `TestChat_NotifiesRecipientOnly`

#### Scenario: Chat notifications respect preferences

- **WHEN** the buyer has disabled `NOTIFICATION_TYPE_CHAT` and the seller replies
- **THEN** no chat notification is created for the buyer
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/chat_test.go` `TestChat_DisabledPreferenceSkips`, `contexts/messaging/notification/internal/store/store_pg_test.go` `TestPrefsRoundtripAndIsolation`

### Requirement: A released referral reward notifies the inviter

`notification` SHALL consume `referral.events` with its own group `notification.referral` and the dead-letter topic `referral.events.notification.dlq`. For `ReferralRewardReleased` it SHALL store one notification of the type PROMOTION for the inviter, in the transaction that records the event, with the code `NOTIFICATION_CODE_REFERRAL_REWARD_RELEASED_REFERRER`, the amount in `params.xu` and the link `/account/referral`, unless the inviter switched that type off. It SHALL ignore `ReferralAttributed`, `ReferralRejected` and every other type. The text SHALL NOT name the invited account. A held reward SHALL send nothing, because it publishes no event.

#### Scenario: Referral reward: The inviter hears about a reward once
- **WHEN** a `ReferralRewardReleased` of 10000 xu is delivered twice
- **THEN** the inviter has one unread notification with `params.xu` 10000, a link to `/account/referral` and no trace of the invited account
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
