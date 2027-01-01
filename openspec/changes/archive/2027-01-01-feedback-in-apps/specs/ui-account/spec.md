## MODIFIED Requirements

### Requirement: Notifications tabs are URL state and read state comes from the server

`/notifications` SHALL filter by `?tab=` (all, order, chat, alert, system) and paginate by `?page=` (20 per
page). Tab labels show counts via `Badge`; unread rows are marked by a brand `Badge` dot with a visually
hidden "Chưa đọc" label. The list SHALL be rendered on the server; only the row links, the "mark all read"
control, the preferences form and the alert subscriptions are client islands. Read state SHALL come from the
server only; nothing about it SHALL be simulated locally. The preferences form SHALL use `Checkbox`,
with pending state and a toast on save, SHALL offer no digest frequency, because no digest is ever sent, and SHALL say that notices about money are always sent. The page SHALL list only notices of the audience BUYER and count and mark only these. A notice of the type MONEY SHALL stand under "Đơn hàng".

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

#### Scenario: No digest option

- **WHEN** a buyer opens the preferences form
- **THEN** it offers the notification types and the save button, and no choice of a digest frequency
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/notifications/page.test.tsx` `offers no digest frequency`

#### Scenario: Notices about money stand with the orders
- **WHEN** a buyer who also sells has a notice about a refund as a buyer and one as a seller, and opens "Đơn hàng" and then marks all as read
- **THEN** only the first is listed, in this tab, the preferences offer no switch for it, and the call names the audience BUYER
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/notifications/page.test.tsx` `notices about money stand with the orders`
