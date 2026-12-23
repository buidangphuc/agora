## Why

An unread notification stays unread for ever: the notification center has no control that changes read state, although `NotificationService.MarkAsRead` exists, is routed by the gateway and is specified in `notification-service-runtime`. The `ui-account` spec forbids a "mark all read" control because it says there is no backend, which is wrong.

## What Changes

- Opening an unread row marks that notification as read, then follows its link. A failed call does not block the navigation.
- "Đánh dấu tất cả đã đọc" is shown while the caller has any unread notification, also when the unread rows lie outside the 100 rows the page loads.
- The `ui-account` requirement and the scenario "No mark-all-read control" are replaced.

## Capabilities

### New Capabilities
none

### Modified Capabilities
- `ui-account`

## Impact

`buyer` (`src/features/notification`, `src/lib/gateway/notification.ts`, `/notifications`) and `e2e`. No contract, service, data or configuration change.

## Non-goals

- No bell or live unread counter in the header.
- No "mark as unread".
- The digest option of the preferences form is unchanged here; it is removed by a later change.

## Non-functional requirements

- Opening an unread row waits for one `MarkAsRead` call. A read row makes no call.
- No new dependency.

## Data classification

No new data is collected, stored or logged. The browser sends a notification id (personal, already shown to its owner).

## Threat model

| Asset | Threat | Mitigation |
|---|---|---|
| Read state of another user | Tampering: a buyer sends the id of someone else's notification | The service matches the id and the principal; a foreign id gives `NotFound` and changes nothing |
| The caller's own read state | Tampering: an empty id reaches `MarkAsRead` from the single action and marks everything | The single action refuses an empty id before any gateway call |
| Notification link | Elevation: none new | The link is the one the row already had; the click adds no other target |
