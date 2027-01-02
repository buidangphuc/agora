## MODIFIED Requirements

### Requirement: Address book supports add, edit, delete and set-default with feedback

`/account/addresses` SHALL list addresses as cards (recipient, phone, full address, a "Mặc định" `Tag` on the
default) with a primary "Thêm địa chỉ mới" `Button`. Create and edit SHALL open a `Modal` form built from
`Input` and the unit lists of `address-administrative-units`; delete SHALL open a confirm `Modal` (no `window.confirm`). Every action SHALL be a Server
Action returning `{ ok, error?, data? }`, call `revalidatePath("/account/addresses")`, show a pending state on
its button, and finish with a success toast or a message in place.

#### Scenario: Adding an address

- **WHEN** a buyer submits a valid address in the add `Modal`
- **THEN** the submit button is pending during the request, the modal closes, a success toast appears and the
  new address card is in the list
- **VERIFIED BY**: `apps/buyer/src/features/address/address.test.tsx` `adds an address: validates, sends, toasts and closes`; `apps/buyer/src/features/address/address.test.tsx` `is pending while the action runs`; `apps/buyer/src/features/address/actions.test.ts` `creates the address, revalidates, and returns it as data`; `apps/buyer/src/app/(shop)/account/addresses/page.test.tsx` `renders inside the AccountShell with the address list`; `apps/buyer/src/lib/gateway/addresses.test.ts` `listAddresses maps proto addresses to view models`; `contexts/identity/identity/internal/rpc/address_test.go` `TestAddressHandler`

#### Scenario: Delete requires confirmation

- **WHEN** a buyer clicks "Xóa" on a non-default address
- **THEN** a confirm `Modal` names the recipient, and the address is deleted only after the confirm button is
  pressed; cancelling or pressing Escape leaves the list unchanged and returns focus to "Xóa"
- **VERIFIED BY**: `apps/buyer/src/features/address/address.test.tsx` `delete asks for confirmation naming the recipient`, `apps/buyer/src/features/address/address.test.tsx` `cancelling with Escape leaves the list unchanged and refocuses Xóa`, `apps/buyer/src/features/address/address.test.tsx` `deletes only after the confirm button is pressed`

#### Scenario: A failed mutation reports an error and keeps state

- **WHEN** set-default fails because the gateway returns an error
- **THEN** a message in place is shown, the previous default keeps its "Mặc định" `Tag`, and the button is enabled
  again
- **VERIFIED BY**: `contexts/identity/identity/internal/store/address_pg_test.go` `TestSetDefaultOnDeletedAddressKeepsCurrentDefault`, `apps/buyer/src/features/address/address.test.tsx` `a failed set-default shows an error toast and re-enables the button`

#### Scenario: Empty address book

- **WHEN** the buyer has no addresses
- **THEN** an `Empty` block with the description "Bạn chưa có địa chỉ nhận hàng nào." and a "Thêm địa chỉ ngay"
  action is shown
- **VERIFIED BY**: `apps/buyer/src/features/address/address.test.tsx` `renders the empty state with its action`

### Requirement: Mutations return a uniform result and always give feedback

Every Server Action used by these routes SHALL return `{ ok: boolean; error?: string; data?: T }` (with
`loginAction`/`registerAction` allowed to `redirect()` on success) and call `revalidatePath` for the route
that shows the changed data. Every control that triggers one SHALL show a pending state, be disabled while
pending, and end with a success toast or a message in place (or inline `Alert` for the login/register forms).

#### Scenario: Action result shape

- **WHEN** any in-scope Server Action fails with a gateway error
- **THEN** it resolves (does not throw) with `{ ok: false, error }` where `error` is a user-readable string
- **VERIFIED BY**: `apps/buyer/src/features/address/actions.test.ts` `setDefaultAddressAction resolves with an error instead of throwing`

#### Scenario: Double submit is blocked

- **WHEN** a user double-clicks any in-scope mutation button
- **THEN** exactly one request is sent
- **VERIFIED BY**: `apps/buyer/src/features/address/address.test.tsx` `is pending while the action runs`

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
- **THEN** the button is pending, then a success toast appears; on failure a message in place appears and the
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

### Requirement: Unread notifications can be marked as read

Opening an unread row SHALL call `MarkAsRead` with the id of that notification once and then follow the row's
link. A row is navigation, not a mutation control: a failed call SHALL NOT stop the navigation and SHALL NOT
show a toast. When the buyer has left the page before the call ends, the link SHALL NOT open. A click with a modifier key or the middle button SHALL keep the browser's own behaviour and still
mark the row as read. An unread row without a link SHALL only be marked as read. A read row SHALL make no call.
The server action for one notification SHALL refuse an empty id without a gateway call, because an empty id
marks every notification of the caller.

While the caller's `total_unread` is above 0, the page SHALL show "Đánh dấu tất cả đã đọc", which marks all of
the caller's notifications as read, is pending while it runs, and ends with a success toast or a message in place.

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
  failure a message in place appears and the unread rows stay unread
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/notifications/page.test.tsx` `mark all as read is pending while it runs, then toasts success`, `apps/buyer/src/app/(shop)/notifications/page.test.tsx` `a failed mark all as read toasts the error and keeps the unread rows`

### Requirement: Referral page shows the code, the totals, a redeem form and the rewards

`/account/referral` SHALL show the referral code (brand-coloured, with a copy `Button`), `Statistic`s for
invited count and total rewards (`PriceTag`/price role), a redeem `FormItem` form, and the rewards ledger as a
`Timeline` with an `Empty` state. The page SHALL offer no control that creates a code, because `referral` creates it on the
first read. Redeem SHALL be a Server Action with pending state and toasts and SHALL revalidate `/account/referral`.

#### Scenario: No code to show

- **WHEN** the read of the referral code returns no code
- **THEN** the page shows "Bạn chưa có mã giới thiệu." and no button "Tạo mã giới thiệu"
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/referral/page.test.tsx` `without a code shows the text and no button that creates one`

#### Scenario: Redeeming an invalid code

- **WHEN** a buyer redeems a code the server rejects
- **THEN** a message in place is shown and the redeem `FormItem` displays the server message as help with
  `aria-invalid="true"`
- **VERIFIED BY**: `apps/buyer/src/features/account/referral/RedeemReferralForm.test.tsx` `S23 shows the refusal in the error toast and under the field`

#### Scenario: No rewards yet

- **WHEN** the rewards list is empty
- **THEN** the `Timeline` area renders `Empty` "Chưa có phần thưởng nào."
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/referral/page.test.tsx` `S19 shows Empty when there are no rewards`
