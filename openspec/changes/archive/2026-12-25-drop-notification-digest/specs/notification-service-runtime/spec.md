## MODIFIED Requirements

### Requirement: Alert and preference RPCs validate input and are always served

`GetNotificationPrefs` SHALL return, for a user with no stored preferences, the defaults: all six real notification types enabled. Preferences SHALL hold the switch per notification type only; the contract keeps number 2 and the name `digest_freq` reserved, because no digest is ever sent. `UpdateNotificationPrefs` SHALL return `InvalidArgument` and store nothing when the request carries no prefs payload (`prefs.ErrNilPrefs`); an empty user id (`alerts.ErrEmptyUser`) SHALL return `InvalidArgument` too. `SubscribeAlert` SHALL require a non-empty `listing_id` and an `AlertType` other than `UNSPECIFIED`, and SHALL be idempotent per `(user, listing, type)`. `UnsubscribeAlert` SHALL require a non-empty `subscription_id`, SHALL succeed when the id is missing or foreign, and SHALL delete only the caller's row. Validation failures SHALL return `InvalidArgument`. These RPCs SHALL be served whenever the service is up; none returns `Unimplemented`.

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
- **THEN** the first response holds the defaults (all six real types enabled), a second `GetNotificationPrefs` shows CHAT disabled, and another user's preferences are unchanged
- **VERIFIED BY**: `notification` `internal/prefs` `TestUpdateRoundtripAndIsolation_PreferencesDefaultAndRoundTripPerUser`

#### Scenario: A missing prefs payload is rejected
- **WHEN** `UpdateNotificationPrefs` is called with no `prefs` field, and again as a direct call with an empty user id
- **THEN** each returns `InvalidArgument`, and a following `GetNotificationPrefs` still returns the defaults
- **VERIFIED BY**: `notification` `internal/prefs` `TestPrefsInputValidation_AMissingPrefsPayloadIsRejected`
