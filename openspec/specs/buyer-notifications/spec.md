# buyer-notifications Specification

## Purpose
Defines which events notify a buyer (chat replies, shipments, price drops), how a notification names its sender, and that delivery survives restarts, broker outages and failed name lookups without duplicates.

## Requirements

### Requirement: Chat message events are written through an outbox

`chat` SHALL write the message-sent event (with its recipient) to an outbox table in the
same database transaction as the message, and a relayer SHALL publish it to `chat.events`
keyed by thread id, preserving creation order within a claimed batch. A message that is
stored SHALL eventually produce its event even if Kafka was unavailable when it was sent;
a message that fails to store SHALL produce no event.

#### Scenario: A message sent while Kafka is down is still delivered

- **WHEN** a seller replies while the relayer cannot reach Kafka, and Kafka comes back
- **THEN** the event is published after recovery and the buyer receives the chat
  notification once
- **VERIFIED BY**: `contexts/messaging/chat/internal/app/run_test.go` `TestMessageSentWhileKafkaDownIsDeliveredAfterRecovery`; `contexts/messaging/notification/internal/app/run_test.go` `TestChatEventBecomesNotificationWithin30s`; `contexts/messaging/notification/internal/events/chat_test.go` `TestChat_RedeliveryAfterRestartNotifiesOnce`

#### Scenario: A failed message write publishes nothing

- **WHEN** storing the message fails after the outbox row would have been written
- **THEN** neither the message nor its outbox row is stored

### Requirement: Notification consumers keep their state across restarts

`notification` SHALL record processed event ids (per consumer) and the listing
consumer's last-seen price and stock in its own Postgres database, so that a restart or
redeploy neither re-notifies a redelivered event nor loses the baseline needed to detect a
price drop or a restock.

#### Scenario: A redelivered event after a restart notifies once

- **WHEN** `notification` restarts after creating a notification but before committing
  the Kafka offset, and the event is redelivered
- **THEN** no second notification is created

#### Scenario: A price drop after a restart is still detected

- **WHEN** a listing was seen at 2,000,000, `notification` restarts, and the price drops
  to 500,000
- **THEN** subscribed buyers receive the price-drop notification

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

### Requirement: A shipped order notifies the buyer with its parcel code

When a seller creates a shipment for an order, `order` SHALL write an `OrderShipped`
event (order id, buyer id, seller id, parcel code, shipped_at) to its outbox in
the same transaction as the shipment, relayed to `order.events` keyed by order id.
`notification` SHALL consume it and create one `NOTIFICATION_TYPE_ORDER` notification
for the buyer, linking to `/account/orders/<order_id>`, with the code `ORDER_SHIPPED_BUYER`,
`params.order_id` and `params.tracking_code`, and no title, body or carrier. When the event has no
tracking number, or only blanks, `params.tracking_code` SHALL be unset. A redelivered event SHALL NOT create a second notification, and the notification
SHALL be skipped when the buyer has disabled `NOTIFICATION_TYPE_ORDER`. Existing consumers of
`order.events` SHALL keep working (they ignore event types they do not handle).

#### Scenario: Shipping the order notifies the buyer

- **WHEN** the seller creates a shipment with a tracking code for the buyer's order
- **THEN** within 30 s the buyer's `ListNotifications` contains one `NOTIFICATION_TYPE_ORDER`
  notification linking to that order and containing the tracking code
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestOrderShipped_NotifiesBuyer`

#### Scenario: Order work: A shipped order reaches the buyer feed once with its parcel code

- **WHEN** an `OrderShipped` event with a tracking code is consumed
- **THEN** the buyer has one notification with the code of a shipped order, the order id and the tracking code, and no title or body
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestOrderShipped_NotifiesBuyer`; `e2e/tests/e2e/features/notification/order_work.feature` `Order work: A shipped order reaches the buyer feed once with its parcel code`

#### Scenario: Order work: A shipped order with a blank tracking code carries only the order id

- **WHEN** an `OrderShipped` event whose tracking code is empty or only blanks is consumed
- **THEN** the notification has the code of a shipped order and the order id, and `params.tracking_code` is unset
- **VERIFIED BY**: `contexts/messaging/notification/internal/events/order_test.go` `TestAShippedOrderWithABlankTrackingCodeCarriesOnlyTheOrderID`

#### Scenario: The shipment event is written with the shipment

- **WHEN** creating the shipment fails after the outbox row would have been written
- **THEN** neither the shipment nor the `OrderShipped` outbox row is stored
- **VERIFIED BY**: `contexts/ordering/order/internal/order/shipment_guard_test.go` `TestCreateShipment_OutboxSameTransaction_Postgres`

#### Scenario: Order analytics ignores the new event

- **WHEN** an `OrderShipped` event is published to `order.events`
- **THEN** `analytics`' order-facts consumer skips it and its offset advances
- **VERIFIED BY**: `contexts/analytics/analytics/internal/events/order_test.go` `TestOrderFactsSkipsOrderShipped`
