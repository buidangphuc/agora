## ADDED Requirements

### Requirement: Notifications tabs are URL state and read state comes from the server

`/notifications` SHALL filter by `?tab=` (all, order, chat, alert, system) and paginate by `?page=` (20 per
page). Tab labels show counts via `Badge`; unread rows are marked by a brand `Badge` dot with a visually
hidden "Chưa đọc" label. The list SHALL be rendered on the server; only the row links, the "mark all read"
control, the preferences form and the alert subscriptions are client islands. Read state SHALL come from the
server only; nothing about it SHALL be simulated locally. The preferences form SHALL use `Checkbox`,
`Select` and `FormItem`, with pending state and a toast on save.

#### Scenario: Tab survives reload and sharing

- **WHEN** a buyer selects the "Đơn hàng" tab and reloads
- **THEN** the URL contains `?tab=order`, the tab is selected, and only order notifications are listed
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/notifications/page.test.tsx` `selects the tab from ?tab= and lists only that group`

#### Scenario: Empty tab

- **WHEN** a tab has no notifications
- **THEN** `Empty` "Chưa có thông báo nào trong mục này." is shown inside the list area
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/notifications/page.test.tsx` `an empty tab shows Empty inside the list area`

#### Scenario: Saving preferences

- **WHEN** a buyer changes a toggle and presses "Lưu"
- **THEN** the button is pending, then a success toast appears; on failure an error toast appears and the
  toggles keep the unsaved values
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/notifications/page.test.tsx` `the save button is busy and disabled until the preferences action resolves`

### Requirement: Unread notifications can be marked as read

Opening an unread row SHALL call `MarkAsRead` with the id of that notification once and then follow the row's
link. A row is navigation, not a mutation control: a failed call SHALL NOT stop the navigation and SHALL NOT
show a toast. When the buyer has left the page before the call ends, the link SHALL NOT open. A click with a modifier key or the middle button SHALL keep the browser's own behaviour and still
mark the row as read. An unread row without a link SHALL only be marked as read. A read row SHALL make no call.
The server action for one notification SHALL refuse an empty id without a gateway call, because an empty id
marks every notification of the caller.

While the caller's `total_unread` is above 0, the page SHALL show "Đánh dấu tất cả đã đọc", which marks all of
the caller's notifications as read, is pending while it runs, and ends with a success or an error toast.

#### Scenario: A buyer clears unread notifications without touching another user

- **WHEN** a buyer with two unread notifications opens one, returns to `/notifications` and then presses "Đánh
  dấu tất cả đã đọc"
- **THEN** one row is unread after the return, none is unread after the button, `GetUnreadCount` returns 0 for
  that buyer and the unread count of another buyer does not change

#### Scenario: Opening an unread row marks it as read once

- **WHEN** a buyer clicks an unread row twice while the first `MarkAsRead` call is running
- **THEN** exactly one call is made with the id of that row, and the link opens after the call ends
- **VERIFIED BY**: `apps/buyer/src/features/notification/NotificationRowLink.test.tsx` `a click on an unread row marks it as read once, then opens its link`

#### Scenario: A failed mark-as-read call still opens the notification

- **WHEN** a buyer clicks an unread row and the action is refused or throws
- **THEN** the link opens
- **VERIFIED BY**: `apps/buyer/src/features/notification/NotificationRowLink.test.tsx` `still opens the link when the action %s`

#### Scenario: A late mark-as-read reply does not move a buyer who left the page

- **WHEN** a buyer clicks an unread row and leaves `/notifications` while the `MarkAsRead` call is running
- **THEN** the link of that row does not open when the call ends
- **VERIFIED BY**: `apps/buyer/src/features/notification/NotificationRowLink.test.tsx` `does not open the link when the buyer left the page before the action ended`

#### Scenario: A modified click on an unread row stays a browser click

- **WHEN** a buyer clicks an unread row with a modifier key or the middle button
- **THEN** the browser's own behaviour is kept and the notification is marked as read
- **VERIFIED BY**: `apps/buyer/src/features/notification/NotificationRowLink.test.tsx` `a %s click marks as read and leaves the navigation to the browser`, `apps/buyer/src/features/notification/NotificationRowLink.test.tsx` `a middle click marks as read, a right click does not`

#### Scenario: An unread row without a link is only marked as read

- **WHEN** a buyer clicks an unread row that has no link
- **THEN** the notification is marked as read and no navigation starts
- **VERIFIED BY**: `apps/buyer/src/features/notification/NotificationRowLink.test.tsx` `a row without a link only marks as read`

#### Scenario: Opening a read row makes no mark-as-read call

- **WHEN** a buyer clicks a row that is already read
- **THEN** no `MarkAsRead` call is made
- **VERIFIED BY**: `apps/buyer/src/features/notification/NotificationRowLink.test.tsx` `a read row makes no call and keeps the link behaviour`

#### Scenario: The single mark-as-read action refuses an empty id

- **WHEN** the server action for one notification is called with an empty id
- **THEN** it resolves with `{ ok: false, error }` and makes 0 gateway calls
- **VERIFIED BY**: `apps/buyer/src/features/notification/actions.test.ts` `refuses an empty id without a gateway call`

#### Scenario: Mark all as read is offered while anything is unread

- **WHEN** `/notifications` renders with `total_unread` 3 and no unread row among the loaded ones
- **THEN** "Đánh dấu tất cả đã đọc" is shown; with `total_unread` 0 it is not
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/notifications/page.test.tsx` `offers mark all as read while anything is unread, also outside the loaded rows`, `apps/buyer/src/app/(shop)/notifications/page.test.tsx` `hides mark all as read when nothing is unread`

#### Scenario: Mark all as read gives feedback

- **WHEN** a buyer presses "Đánh dấu tất cả đã đọc"
- **THEN** the button is pending and a second press makes no second call, then a success toast appears; on
  failure an error toast appears and the unread rows stay unread
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/notifications/page.test.tsx` `mark all as read is pending while it runs, then toasts success`, `apps/buyer/src/app/(shop)/notifications/page.test.tsx` `a failed mark all as read toasts the error and keeps the unread rows`

## REMOVED Requirements

### Requirement: Notifications tabs are URL state and the list is server-rendered

**Reason**: the scenario "No mark-all-read control" was written because the page had no backend for it; `NotificationService.MarkAsRead` exists and the page now uses it.
**Migration**: Replaced by "Notifications tabs are URL state and read state comes from the server", which keeps the other scenarios unchanged, and by "Unread notifications can be marked as read".
