## ADDED Requirements

### Requirement: Back in stock follows seller edits while order stock events keep the level current

The listing consumer SHALL store the last-seen stock of a listing from every `ListingChanged` and every `ListingStockChanged` (for a listing it has not seen before as well), in `listing_last_seen`. A `ListingStockChanged` SHALL NOT fire a back-in-stock alert, whatever its stock transition. A `ListingChanged` SHALL fire one back-in-stock alert per subscriber only when the stored last-seen stock is known and equal to 0 and the event's stock is above 0; the first sight of a listing through `ListingChanged` with no stored level SHALL fire nothing. The low-stock rules SHALL stay as they are.

#### Scenario: A restock after orders sold the listing out alerts
- **GIVEN** a subscriber to back-in-stock for a listing last seen with stock 5 by `ListingChanged`
- **WHEN** `ListingStockChanged` events take its stock to 3 and then 0, and a seller edit then produces `ListingChanged` with stock 10
- **THEN** the subscriber receives exactly one `NOTIFICATION_TYPE_BACK_IN_STOCK` notification and the last-seen stock is 10
- **VERIFIED BY**: team-notification `internal/events` `TestBackInStockFiresAfterOrdersSoldOut`

#### Scenario: A stock event that raises stock never alerts
- **GIVEN** a subscriber and a listing whose last-seen stock is 0
- **WHEN** a `ListingStockChanged` with stock 4 (a cancelled order released units) is consumed
- **THEN** no notification is created and the last-seen stock is 4
- **VERIFIED BY**: team-notification `internal/events` `TestStockEventNeverFiresBackInStock`

#### Scenario: A listing seen first through a stock event keeps a baseline
- **GIVEN** a subscriber and no `listing_last_seen` row for the listing
- **WHEN** a `ListingStockChanged` with stock 0 is consumed and then a `ListingChanged` with stock 6
- **THEN** the subscriber receives one back-in-stock notification
- **VERIFIED BY**: team-notification `internal/events` `TestStockEventCreatesBaselineForUnseenListing`

#### Scenario: An unknown prior level does not fire
- **WHEN** the first event for a listing is a `ListingChanged` with stock 6
- **THEN** no back-in-stock notification is created
- **VERIFIED BY**: team-notification `internal/events` `TestBackInStock_UnknownPrior_DoesNotFire`

#### Scenario: A seller edit that leaves stock at zero does not fire
- **GIVEN** a listing whose last-seen stock is 0 from a stock event
- **WHEN** a `ListingChanged` with a new title and stock 0 is consumed
- **THEN** no notification is created
- **VERIFIED BY**: team-notification `internal/events` `TestBackInStockNotFiredWhenStockStaysZero`

#### Scenario: The baseline survives a restart
- **WHEN** a stock event takes the last-seen stock to 0, the service restarts, and a `ListingChanged` with stock 5 arrives
- **THEN** the alert fires once
- **VERIFIED BY**: team-notification `internal/events` `TestRestockDetectedAfterRestart`

#### Scenario: Only the listing's own subscribers are notified
- **GIVEN** user A subscribed to back-in-stock on listing L1 and user B on listing L2
- **WHEN** a `ListingChanged` takes L1 from stock 0 to 5
- **THEN** A receives one notification and B receives none
- **VERIFIED BY**: team-notification `internal/events` `TestBackInStockNotifiesOnlySubscribersOfThatListing`

#### Scenario: A stock event without a listing id is parked
- **WHEN** a `ListingStockChanged` with an empty `listing_id` is consumed
- **THEN** the record goes to the DLQ without retry and no row changes
- **VERIFIED BY**: team-notification `internal/events` `TestStockEventMissingListingIdIsPermanent`

#### Scenario: Back in stock after orders sold the listing out
- **GIVEN** a buyer subscribed to back-in-stock on a listing that the seller sold out through orders
- **WHEN** the seller restocks the listing through the gateway
- **THEN** within 30 seconds the buyer's `ListNotifications` holds one back-in-stock notification
- **VERIFIED BY**: platform-e2e/tests/e2e/features/notification/alerts.feature::Back in stock after orders sold the listing out

### Requirement: The unread total counts unread notifications only

`ListNotifications.total_unread` SHALL be the number of the calling user's notifications with `is_read` false, independent of the page requested, and SHALL equal `GetUnreadCount` for that user at the same moment.

#### Scenario: Read rows are not counted
- **GIVEN** user U1 has 5 notifications of which 3 are read
- **WHEN** U1 calls `ListNotifications`
- **THEN** `total_unread` is 2 and it is the same for page 2
- **VERIFIED BY**: team-notification `internal/rpc` `TestListNotificationsTotalUnreadCountsUnreadOnly`

#### Scenario: Marking read lowers the total
- **WHEN** U1 marks one unread notification read and lists again
- **THEN** `total_unread` is 1
- **VERIFIED BY**: team-notification `internal/rpc` `TestListNotificationsTotalUnreadFollowsMarkAsRead`

#### Scenario: A user with no unread rows reads zero and another user's rows are not counted
- **GIVEN** U1 has only read notifications and U2 has 4 unread
- **WHEN** U1 calls `ListNotifications`
- **THEN** `total_unread` is 0
- **VERIFIED BY**: team-notification `internal/rpc` `TestListNotificationsTotalUnreadIsPerUser`

#### Scenario: An anonymous caller is unauthenticated
- **WHEN** an anonymous caller calls `ListNotifications`
- **THEN** the call fails `Unauthenticated`
- **VERIFIED BY**: team-notification `internal/rpc` `TestListNotificationsAnonymousUnauthenticated`

### Requirement: Notification and alert ids carry a full UUID

A notification SHALL get the id `noti_` followed by a full 36-character UUID and an alert subscription the id `alert_` followed by a full 36-character UUID (41 and 42 characters, inside the 64-character column). An id supplied by the caller of the store SHALL be kept.

#### Scenario: A created notification has a full UUID id
- **WHEN** the consumer creates a notification
- **THEN** its id matches `^noti_[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`
- **VERIFIED BY**: team-notification `internal/store` `TestCreateNotificationIdIsFullUUID`

#### Scenario: A subscription has a full UUID id
- **WHEN** a user subscribes to an alert
- **THEN** the subscription id matches `^alert_` followed by a full UUID
- **VERIFIED BY**: team-notification `internal/store` `TestCreateAlertIdIsFullUUID`

#### Scenario: A large fan-out creates distinct ids
- **WHEN** a listing event fans out to 2000 subscribers
- **THEN** 2000 notifications exist with 2000 distinct ids and the event is applied once
- **VERIFIED BY**: team-notification `internal/events` `TestFanOutToManySubscribersCreatesDistinctIds_Postgres`

#### Scenario: A caller-supplied id is kept
- **WHEN** the store creates a notification whose `id` is `noti_fixed`
- **THEN** the stored id is `noti_fixed`
- **VERIFIED BY**: team-notification `internal/store` `TestCreateNotificationKeepsSuppliedId`

#### Scenario: A colliding supplied id is refused and overwrites nothing
- **GIVEN** a stored notification with id `noti_fixed`
- **WHEN** the store creates another notification with the same id
- **THEN** the call fails with a unique violation and the first row is unchanged
- **VERIFIED BY**: team-notification `internal/store` `TestCreateNotificationDuplicateIdRefused`
