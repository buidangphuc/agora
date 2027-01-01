## MODIFIED Requirements

### Requirement: Alert and preference RPCs validate input and are always served

`GetNotificationPrefs` SHALL return, for a user with no stored preferences, the defaults: the six types that can be switched off, all enabled. `NOTIFICATION_TYPE_MONEY` is not among them, because it cannot be switched off (`money-notices`). Preferences SHALL hold the switch per notification type only; the contract keeps number 2 and the name `digest_freq` reserved, because no digest is ever sent. `UpdateNotificationPrefs` SHALL return `InvalidArgument` and store nothing when the request carries no prefs payload (`prefs.ErrNilPrefs`); an empty user id (`alerts.ErrEmptyUser`) SHALL return `InvalidArgument` too. `SubscribeAlert` SHALL require a non-empty `listing_id` and an `AlertType` other than `UNSPECIFIED`, and SHALL be idempotent per `(user, listing, type)`. `UnsubscribeAlert` SHALL require a non-empty `subscription_id`, SHALL succeed when the id is missing or foreign, and SHALL delete only the caller's row. Validation failures SHALL return `InvalidArgument`. These RPCs SHALL be served whenever the service is up; none returns `Unimplemented`.

#### Scenario: Subscribing twice returns the same subscription
- **WHEN** a user calls `SubscribeAlert` twice for the same listing and type
- **THEN** both responses carry the same subscription id and `ListAlertSubscriptions` returns one row
- **VERIFIED BY**: `notification` `internal/rpc` `TestSubscribeAlertIsIdempotent`

#### Scenario: An invalid subscription is rejected
- **WHEN** `SubscribeAlert` is called with an empty `listing_id`, or with `ALERT_TYPE_UNSPECIFIED`
- **THEN** each call returns `InvalidArgument` and no row is created
- **VERIFIED BY**: `notification` `internal/rpc` `TestSubscribeAlertValidationIsInvalidArgument`

#### Scenario: Unsubscribing another user's subscription changes nothing
- **WHEN** U1 calls `UnsubscribeAlert` with U2's subscription id
- **THEN** the call succeeds and U2's subscription still exists
- **VERIFIED BY**: `notification` `internal/rpc` `TestUnsubscribeForeignSubscriptionIsNoOp`

#### Scenario: Preferences default and round-trip per user
- **WHEN** a user with no stored preferences calls `GetNotificationPrefs`, then `UpdateNotificationPrefs` disabling `NOTIFICATION_TYPE_CHAT`
- **THEN** the first response holds the defaults (the six types that can be switched off, all enabled), a second `GetNotificationPrefs` shows CHAT disabled, and another user's preferences are unchanged
- **VERIFIED BY**: `notification` `internal/prefs` `TestUpdateRoundtripAndIsolation_PreferencesDefaultAndRoundTripPerUser`

#### Scenario: A missing prefs payload is rejected
- **WHEN** `UpdateNotificationPrefs` is called with no `prefs` field, and again as a direct call with an empty user id
- **THEN** each returns `InvalidArgument`, and a following `GetNotificationPrefs` still returns the defaults
- **VERIFIED BY**: `notification` `internal/prefs` `TestPrefsInputValidation_AMissingPrefsPayloadIsRejected`

### Requirement: The unread total counts unread notifications only

`ListNotifications.total_unread` SHALL be the number of the calling user's notifications with `is_read` false, independent of the page requested, and SHALL equal `GetUnreadCount` for that user and the same audience at the same moment (`notice-audience`).

#### Scenario: Read rows are not counted
- **GIVEN** user U1 has 5 notifications of which 3 are read
- **WHEN** U1 calls `ListNotifications`
- **THEN** `total_unread` is 2 and it is the same for page 2
- **VERIFIED BY**: `notification` `internal/rpc` `TestListNotificationsTotalUnreadCountsUnreadOnly`

#### Scenario: Marking read lowers the total
- **WHEN** U1 marks one unread notification read and lists again
- **THEN** `total_unread` is 1
- **VERIFIED BY**: `notification` `internal/rpc` `TestListNotificationsTotalUnreadFollowsMarkAsRead`

#### Scenario: A user with no unread rows reads zero and another user's rows are not counted
- **GIVEN** U1 has only read notifications and U2 has 4 unread
- **WHEN** U1 calls `ListNotifications`
- **THEN** `total_unread` is 0
- **VERIFIED BY**: `notification` `internal/rpc` `TestListNotificationsTotalUnreadIsPerUser`

#### Scenario: An anonymous caller is unauthenticated
- **WHEN** an anonymous caller calls `ListNotifications`
- **THEN** the call fails `Unauthenticated`
- **VERIFIED BY**: `notification` `internal/rpc` `TestListNotificationsAnonymousUnauthenticated`

### Requirement: Notification RPCs serve only the calling user's data

Every notification RPC (`ListNotifications`, `MarkAsRead`, `GetUnreadCount`, `SubscribeAlert`, `UnsubscribeAlert`, `ListAlertSubscriptions`, `GetNotificationPrefs`, `UpdateNotificationPrefs`) SHALL resolve the owner with `auth.RequireUser` and scope every query to that user id. A missing or anonymous principal SHALL give `Unauthenticated`; a service principal SHALL give `PermissionDenied`; a notification id that does not exist or belongs to another user SHALL give `NotFound` from `MarkAsRead`, and an empty `id` SHALL mark all of the caller's notifications read, or those of the audience that the request names, and no other user's. `ListNotifications` SHALL order newest first, default `page_size` to 20 and `page_number` to 1, clamp `page_size` to at most 100, and return `total_unread`. A store error SHALL reach the caller only as `Internal` with the message `internal error`.

#### Scenario: A user sees only their own notifications
- **WHEN** users U1 and U2 each have two notifications and U1 calls `ListNotifications`
- **THEN** the response has U1's two notifications newest first, `total_unread` is 2 for unread rows, and none belongs to U2
- **VERIFIED BY**: `notification` `internal/rpc` `TestUsersDoNotSeeEachOthersData`

#### Scenario: Another user's notification id is NotFound
- **WHEN** U1 calls `MarkAsRead` with the id of U2's notification
- **THEN** the call returns `NotFound` and U2's notification is still unread
- **VERIFIED BY**: `notification` `internal/rpc` `TestMarkAsReadOtherUsersNotificationIsNotFound`

#### Scenario: An empty id marks all of the caller's notifications read
- **WHEN** U1 (three unread) and U2 (two unread) exist and U1 calls `MarkAsRead` with an empty `id`
- **THEN** U1's `GetUnreadCount` returns 0 and U2's still returns 2
- **VERIFIED BY**: `notification` `internal/rpc` `TestMarkAsReadEmptyIDMarksAllOfCallerOnly`

#### Scenario: Listing stays fast at 10,000 rows per user
- **WHEN** one user has 10,000 notifications and `ListNotifications`, `GetUnreadCount` and `MarkAsRead` (one id) each run 200 times on Postgres
- **THEN** the p95 latency of each is under 100 ms
- **VERIFIED BY**: `notification` `internal/store` `TestInboxQueriesP95At10kRows`

#### Scenario: Principal types are enforced on every per-user RPC
- **WHEN** each per-user RPC is called with no principal, with an anonymous principal and with a service principal
- **THEN** the first two return `Unauthenticated` and the third returns `PermissionDenied`, and no row is read or written
- **VERIFIED BY**: `notification` `internal/rpc` `TestPerUserRPCsRequireAUserPrincipal`

#### Scenario: The page size is clamped at the boundaries
- **WHEN** `ListNotifications` is called with `page_size` 0, 100, 101 and `page_number` 0 on a user with 150 notifications
- **THEN** the responses hold 20, 100 and 100 notifications, and `page_number` 0 behaves as page 1
- **VERIFIED BY**: `notification` `internal/rpc` `TestListNotificationsPageSizeClamp`

#### Scenario: A store failure is not leaked
- **WHEN** the store returns an error whose text contains a SQL fragment and a user id
- **THEN** the caller receives `Internal` with the message `internal error` and the text appears in the server log only
- **VERIFIED BY**: `notification` `internal/rpc` `TestMapErrsHideInternalCause`

#### Scenario: A unique-key violation maps to AlreadyExists
- **WHEN** a store call fails with SQLSTATE 23505
- **THEN** the caller receives `AlreadyExists`
- **VERIFIED BY**: `notification` `internal/rpc` `TestUniqueViolationMapsToAlreadyExists`
