# ui-account Specification

## Purpose
Defines the account and authentication screens of `buyer` (`/login`, `/register`,
`/account/addresses`, `/account/security`, `/account/referral`,
`/account/following`, `/favorites`, `/notifications`), modelled on Ant Design Pro's Account Settings,
Account Center and Login/Register templates and built only from the core components of `ui-components`.

## Requirements

### Requirement: Account pages share a URL-driven settings shell

The four `/account/addresses`, `/account/security`, `/account/referral` and
`/account/following` pages SHALL render inside a server `AccountShell` with a `Breadcrumb`, an `h1` (24px),
and a navigation menu whose items are links. The active item SHALL be derived from the route (not client
state) and carry `aria-current="page"`. On desktop the menu is a 240px left column; at 375px it is a single
horizontally scrollable row above the content with no page-level horizontal scroll.

#### Scenario: The menu reflects the URL

- **WHEN** a signed-in buyer opens `/account/security`
- **THEN** the "Bảo mật" menu item has `aria-current="page"`, the others do not, and the `h1` is "Bảo mật
  tài khoản"
- **VERIFIED BY**: `apps/buyer/src/features/account/AccountShell.test.tsx` `labels the menu landmark and marks only the current entry`

#### Scenario: Menu navigation is a real navigation

- **WHEN** the buyer clicks "Giới thiệu" in the menu and then uses the browser Back button
- **THEN** the URL becomes `/account/referral` and Back returns to `/account/security` with that page
  re-rendered

#### Scenario: Menu collapses on mobile

- **WHEN** the viewport is 375px wide
- **THEN** the menu renders as one scrollable row above the content and `document.documentElement.scrollWidth`
  does not exceed the viewport width
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/responsive.test.tsx` `settings pages: menu beside content from lg, one scrollable row below`; `apps/buyer/src/features/account/AccountShell.test.tsx` `scrolls the menu row on mobile and becomes a 240px column from lg`; `e2e/tests/e2e/features/frontend/account_ui.feature` `No horizontal scroll on mobile`

### Requirement: Account pages require a session

Every account page except `/login` and `/register` SHALL redirect an anonymous visitor to `/login` without
rendering account data.

#### Scenario: Anonymous visitor is redirected

- **WHEN** an anonymous visitor opens `/account/addresses`
- **THEN** they are redirected to `/login` and no address data is in the response
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/addresses/page.test.tsx` `redirects an anonymous visitor to /login`

### Requirement: Login and register use validated FormItems with an inline error Alert

`/login` and `/register` SHALL render a centred `Card` containing one `FormItem` per field (label bound to
the control, `required` mark, `help` text), preserving the control `name`s `identifier`, `password` and (register)
`phone`, `displayName`, `email` and `role`. The login SHALL ask for a phone number or an email address, and no screen SHALL ask for or show a username. The submit `Button` SHALL show `isLoading` and be disabled while the action is pending. Failures SHALL
render an `Alert type="error"` with `role="alert"` above the submit button; success redirects as today.

#### Scenario: Required fields are validated before submit

- **WHEN** a visitor submits `/login` with an empty identifier
- **THEN** no request is sent, the identifier `FormItem` shows help text and `aria-invalid="true"`, and focus
  moves to the identifier input
- **VERIFIED BY**: `apps/buyer/src/features/auth/forms.test.tsx` `blocks an empty identifier, shows help, marks it invalid and focuses it`

#### Scenario: Pending submit is visible and inert

- **WHEN** a visitor submits valid credentials
- **THEN** the submit button shows a spinner, has `aria-busy="true"`, keeps its width, and a second click does
  not send a second request
- **VERIFIED BY**: `apps/buyer/src/features/auth/forms.test.tsx` `is pending, busy and inert while the action runs`; `packages/web/ui/src/adapters/Button.test.tsx` `a loading submit button does not submit its form`; `packages/web/ui/src/adapters/Button.test.tsx` `a loading button shows a spinner, keeps its label and blocks clicks`; `packages/web/ui/src/ui.test.tsx` `keeps the label in layout under the spinner so the width does not change`

#### Scenario: Wrong credentials show an inline error

- **WHEN** the gateway rejects the credentials
- **THEN** an error `Alert` with `role="alert"` reading "Số điện thoại, email hoặc mật khẩu không chính xác." is
  shown, the typed identifier is kept, the password is cleared, and the user remains on `/login`
- **VERIFIED BY**: `apps/buyer/src/features/auth/forms.test.tsx` `keeps the typed identifier and clears the password after a failure`, `apps/buyer/src/features/auth/actions.test.ts` `maps Unauthenticated to an invalid-credentials error`

#### Scenario: Register enforces the minimum lengths

- **WHEN** a visitor enters an invalid phone number, a 3-character password or a password over 72 bytes on `/register`
- **THEN** the matching `FormItem` shows its own help text and the form is not submitted
- **VERIFIED BY**: `apps/buyer/src/features/auth/forms.test.tsx` `enforces the minimum lengths before submit`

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

### Requirement: Security page lists sessions and login history in Tables

`/account/security` SHALL show "Phiên đăng nhập" and "Lịch sử đăng nhập" as `Table`s (device/IP/last seen,
user-agent/IP/time/result). Login result SHALL render as a `Tag` (Thành công success, Thất bại danger). Revoke
SHALL open a confirm `Modal`, use a pending state, call a Server Action that revalidates the page, and end
with a toast. Rows beyond 20 SHALL be paginated with `Pagination` via `?page=`.

#### Scenario: Revoking a session

- **WHEN** a buyer confirms "Thu hồi" on an active session
- **THEN** the button is pending, a success toast appears, and after revalidation that row shows "Đã thu hồi"
  with no Revoke button
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/security/page.test.tsx` `revoking a session asks for confirmation, then toasts`; `apps/buyer/src/app/(shop)/account/security/page.test.tsx` `the confirm button is busy while revoking`; `apps/buyer/src/app/(shop)/account/security/page.test.tsx` `shows the shell, both sections and result Tags`; `contexts/identity/identity/internal/rpc/session_test.go` `TestSessionHandler_ListAndRevoke`

#### Scenario: Empty history

- **WHEN** the buyer has no login history rows
- **THEN** the history `Table` renders an `Empty` with "Chưa có lịch sử đăng nhập."
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/security/page.test.tsx` `renders Empty for an empty history`

#### Scenario: Gateway read failure

- **WHEN** the sessions request fails
- **THEN** the sessions section shows an inline `Alert type="error"` with a "Thử lại" action that reloads the
  route, and the history section still renders
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/security/page.test.tsx` `a failed sessions read shows an inline Alert with retry`, `apps/buyer/src/lib/gateway/outage.test.ts` `listSessions: empty list stays empty, an RPC error throws`

### Requirement: Following page is URL-tabbed and skeleton-backed

`/account/following` SHALL render a summary `Card` and `Tabs` for "Gian hàng" and "Sản phẩm" selected by
`?tab=shops|items` (default `shops`). Shop cards use `Avatar`, show the name of the shop from `shop` (fallback "Shop #" followed by the first 6
characters of the id only when the name is empty), and link to `/shop/{shop id}`, or with the owner id when there is no shop; products link to
`/listing/{id}`. The product feed SHALL load behind Suspense with a `Skeleton` of the final list height.

#### Scenario: Tab is held in the URL

- **WHEN** a buyer opens `/account/following?tab=items`
- **THEN** the "Sản phẩm" tab is selected (`aria-selected="true"`) on first render without client JS
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/following/page.test.tsx` `?tab=items selects the items tab and renders the feed`

#### Scenario: Shop cards show the real shop name

- **WHEN** a buyer follows a shop named "Cửa hàng Hoa Mai"
- **THEN** the shop card shows "Cửa hàng Hoa Mai" and not "Shop #"
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/following/page.test.tsx` `shop cards show the real shop name and link to the shop`; `apps/buyer/src/lib/gateway/follow.contract.test.ts` `listFollowedSellers reads generated messages`; `apps/buyer/src/lib/gateway/follow.test.ts` `listFollowedSellers resolves names with one batch call`; `contexts/community/engagement/internal/rpc/engagement_test.go` `Follow Seller feed roundtrip`

#### Scenario: Empty shop name falls back

- **WHEN** a followed seller has no shop or its name is empty
- **THEN** its card shows "Shop #" followed by the first 6 characters of the shop id
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/following/page.test.tsx` `an empty shop name falls back to Shop # and the first 6 characters`

#### Scenario: Empty follow list

- **WHEN** the buyer follows no shops
- **THEN** the shops tab shows `Empty` "Bạn chưa theo dõi gian hàng nào." with a "Khám phá gian hàng" action
  linking to `/search`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/account/following/page.test.tsx` `an empty follow list shows Empty with a link to /search`

### Requirement: Favorites page keeps URL state and reuses ListingGrid unchanged

`/favorites` SHALL show a header with the total as a `Badge`, the collections manager, and the favourites in
the existing `ListingGrid`, filtered by `?collection=<id>` and paginated by `?page=N` with `Pagination`. When
there are no items it SHALL show `Empty` (collection-specific text) with a "Khám phá sản phẩm ngay" action. An
unknown collection id SHALL render a `Result status="404"` with a link back to `/favorites`.

#### Scenario: Collection filter in the URL

- **WHEN** a buyer selects a collection
- **THEN** the URL becomes `/favorites?collection=<id>`, the header shows the collection name, and reloading
  the page shows the same items
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/favorites/page.test.tsx` `an active collection filters by id and shows its name`, `contexts/community/engagement/internal/store/paging_test.go` `TestDefaultPageSizesPerList`

#### Scenario: Unknown collection

- **WHEN** a buyer opens `/favorites?collection=does-not-exist`
- **THEN** a `Result` explains the collection was not found and offers "Xem tất cả sản phẩm yêu thích"
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/favorites/page.test.tsx` `an unknown collection renders a 404 Result with a way back`

#### Scenario: Collection management gives feedback

- **WHEN** a buyer creates a collection
- **THEN** the create button is pending and disabled, a success toast appears, and the new collection is listed
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/favorites/page.test.tsx` `create is pending/disabled, then toasts and lists the new collection`; `apps/buyer/src/app/(shop)/favorites/page.test.tsx` `create is busy while the action runs`; `apps/buyer/src/lib/gateway/engagement.contract.test.ts` `createCollection reads a generated Collection`; `contexts/community/engagement/internal/rpc/collections_contract_test.go` `TestCollectionRPCsAnswerTheContractFields`; `contexts/community/engagement/internal/rpc/collections_contract_test.go` `TestCollectionRPCsRefuseAnonymous`

### Requirement: Every account route has a loading and an error state

Each of the eight routes SHALL provide a route `loading.tsx` whose `Skeleton` matches the final footprint
(shell, header and card heights), so content replaces it without layout shift, and SHALL surface route-level
failures through `error.tsx` as `Result status="error"` with a "Thử lại" action. Images (shop avatars) SHALL
use `Image` with a fixed aspect; images below the fold SHALL be lazy.

#### Scenario: Skeleton matches the content

- **WHEN** `/account/security` is loaded with a throttled gateway
- **THEN** a `Skeleton` with the shell and two section placeholders is shown first and the measured
  Cumulative Layout Shift for the page is 0

#### Scenario: Route error offers recovery

- **WHEN** a gateway call throws during rendering of `/notifications`
- **THEN** a `Result status="error"` is shown with a "Thử lại" button that re-renders the route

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

### Requirement: Type scale and brand colour discipline

These screens SHALL use only the 12/14/16/20/24px type scale and Tier 2/3 tokens (no raw hex or arbitrary
values), and SHALL use the brand colour only for primary CTAs, prices/reward amounts, the referral code and
unread badges.

#### Scenario: Token lint is clean

- **WHEN** `fe-checks tokens` runs on the files of this change
- **THEN** it reports 0 violations

### Requirement: Responsive layout at mobile and desktop

All eight routes SHALL be usable at 375px and at 1280px: at 375px content is a single column with no
horizontal page scroll, form buttons are full-width, interactive targets are at least 40px high, and `Modal`s
fill the width; at 1280px the settings pages show the 240px menu beside a `max-w-3xl` content column.

#### Scenario: No horizontal scroll on mobile

- **WHEN** each of the eight routes is rendered at 375px wide for a signed-in buyer
- **THEN** `document.documentElement.scrollWidth` is not greater than 375

#### Scenario: Desktop layout

- **WHEN** `/account/addresses` is rendered at 1280px wide
- **THEN** the menu column is visible to the left of the content
- **VERIFIED BY**: `apps/buyer/src/features/account/AccountShell.test.tsx` `scrolls the menu row on mobile and becomes a 240px column from lg`; `apps/buyer/src/app/(shop)/account/responsive.test.tsx` `settings pages: menu beside content from lg, one scrollable row below`

### Requirement: Tracking hooks are unchanged

The redesign SHALL NOT alter impression, click or attribution tracking: `ListingGrid`/`ListingCard` on
`/favorites` keep their `TrackLink`/`TrackImpression` behaviour and `data-*` attributes, notification rows
keep `data-testid="notification-item"` and `data-type`, alert rows keep `data-testid="alert-subscription"`
and `data-type`, and `AnalyticsProvider` still wraps the pages.

#### Scenario: Favorites impressions and clicks still fire

- **WHEN** `/favorites` renders a grid of listings and the buyer clicks one
- **THEN** the same impression events and the same click event with its placement attribution are emitted as
  before this change
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/favorites/page.listId.test.tsx` `[Fan-out rows share a group id] beacons and view_item_list carry item list id favorites`

#### Scenario: Test hooks are preserved

- **WHEN** `/notifications` renders notifications and alert subscriptions
- **THEN** each row exposes `data-testid="notification-item"` or `data-testid="alert-subscription"` and a
  `data-type` value as before
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/notifications/page.test.tsx` `keeps data-testid and data-type on notification and alert rows`; `contexts/messaging/notification/internal/events/listing_test.go` `TestPriceDrop_MatchingSubscription_CreatesOneNotification`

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

### Requirement: Buyers give, change and confirm an email address

The sign-up form SHALL require an email address and show an address error at the field. `/account/security` SHALL show an email block with the confirmed address, the pending address, a form that changes the address with the current password, and a control that sends the link again. `/verify-email` SHALL read the token from the URL fragment, remove the fragment with `history.replaceState` before anything else runs, and call `ConfirmEmail` only when the user presses the button. An unknown, used or expired link SHALL show one message with a link to `/account/security`. The page SHALL be `noindex` and SHALL work without a session.

#### Scenario: Account email: A new buyer confirms the address from the mailed link
- **WHEN** a visitor signs up in the browser with an address, opens the mailed link and presses the confirm button
- **THEN** the page reports success, the address bar holds no token, and `/account/security` shows the address as confirmed

#### Scenario: Account email: The sign-up form refuses a missing address
- **WHEN** a visitor submits the sign-up form without an address or with an invalid one
- **THEN** the form shows an error at the field and makes no `Register` call
- **VERIFIED BY**: `apps/buyer/src/features/auth/RegisterForm.test.tsx` `requires a valid email address`

#### Scenario: Account email: The security page shows the state of the address
- **WHEN** a user without an address, with a pending address, and with a confirmed and a pending address opens `/account/security`
- **THEN** the block shows the matching state, and the resend control only while an address is pending
- **VERIFIED BY**: `apps/buyer/src/features/account/EmailBlock.test.tsx` `shows no, a pending and a confirmed address`

#### Scenario: Account email: A refused change is reported and keeps the address
- **WHEN** the change is refused for a wrong password, an invalid address or too many mails
- **THEN** the block shows a message for that reason and still shows the earlier address
- **VERIFIED BY**: `apps/buyer/src/features/account/EmailBlock.test.tsx` `a refused change %s`

#### Scenario: Account email: Opening the link confirms nothing without the button
- **WHEN** the page is opened with a token in the fragment and the button is not pressed
- **THEN** no `ConfirmEmail` call is made and the fragment is gone from the address
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/verify-email/VerifyEmail.test.tsx` `removes the token from the address and waits for the button`

#### Scenario: Account email: An invalid link shows one message
- **WHEN** the page has no token, or `ConfirmEmail` refuses it
- **THEN** one message says that the link is not valid any more and links to `/account/security`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/verify-email/VerifyEmail.test.tsx` `a missing or refused token shows one message`

### Requirement: Buyers replace a forgotten password through a mailed link

The login pages of the buyer and the seller app SHALL link to `/forgot-password` of the buyer app, which asks for the phone number or email address and shows the same confirmation for every account. A call that is refused or fails SHALL show one error that does not depend on the account. The mailed link SHALL open `/reset-password`, which SHALL read the token from the URL fragment, remove the fragment before anything else runs, and post it with the new password. A password under 4 characters or over 72 bytes SHALL show a message at the field and send nothing. A successful reset SHALL lead to the login page without signing in.

#### Scenario: Password reset: A buyer sets a new password from the mailed link
- **WHEN** a buyer with a confirmed address, two sessions and an unused hand-off code asks for a link in the browser, opens it and sets a new password
- **THEN** the address bar holds no token, the login page is open without a session, both sessions are refused at refresh and at the gateway, the hand-off code and the old password are refused, the new password signs in, and the link is refused the second time
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/password_reset_ui.feature` `Password reset: A buyer sets a new password from the mailed link`, `apps/buyer/src/app/(shop)/reset-password/ResetPasswordForm.test.tsx` `removes the token from the address and goes to the login page after the reset`, `apps/buyer/src/features/auth/forms.test.tsx` `links to the page that asks for a reset link`

#### Scenario: Password reset: The request screen shows one confirmation
- **WHEN** a visitor sends a phone number or an address on `/forgot-password`
- **THEN** an accepted request shows one confirmation that does not depend on the account, names the 15 minutes, says to ask again when no mail arrives and to contact support without a confirmed address; a refused or failed request shows one error and keeps what was typed
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/forgot-password/ForgotPasswordForm.test.tsx` `shows the confirmation with the way out for an account without an address`, `apps/buyer/src/app/(shop)/forgot-password/ForgotPasswordForm.test.tsx` `a failed request keeps the name for another try`, `apps/buyer/src/app/(shop)/forgot-password/actions.test.ts` `reports every refusal and outage alike`

#### Scenario: Password reset: A dead link shows one message
- **WHEN** `/reset-password` has no token, or `ResetPassword` refuses it
- **THEN** one message says that the link is not valid any more and links to `/forgot-password`
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/reset-password/ResetPasswordForm.test.tsx` `a missing or refused token shows one message with a link to ask again`, `apps/buyer/src/app/(shop)/reset-password/actions.test.ts` `tells a refused link from an outage`

#### Scenario: Password reset: A password of a wrong length is refused at the field
- **WHEN** a buyer enters 3 characters, or 73 bytes, on `/reset-password`
- **THEN** the field shows its own message and has the focus, nothing is sent, and a password of 72 bytes is sent
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/reset-password/ResetPasswordForm.test.tsx` `refuses a password under the minimum without a request`, `apps/buyer/src/app/(shop)/reset-password/ResetPasswordForm.test.tsx` `refuses a password over 72 bytes without a request`

#### Scenario: Password reset: The token and the password stay out of analytics
- **WHEN** a buyer with analytics consent opens the link and sets a new password
- **THEN** no `dataLayer` entry and no beacon contains the token or the password
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/reset-password/ResetPasswordForm.test.tsx` `no dataLayer entry and no beacon holds the token or the password`

#### Scenario: Password reset: The seller login links to the request screen
- **WHEN** a seller opens the seller `/login` page
- **THEN** "Quên mật khẩu?" links to `/forgot-password` on the buyer app
- **VERIFIED BY**: `apps/seller/src/features/auth/LoginForm.test.tsx` `sends a seller who forgot the password to the buyer app`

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

### Requirement: Buyers see their phone number and edit their display name
`/register` SHALL offer an optional display name. `/account/security` SHALL show the phone number of the account and a form with the display name, saved through a Server Action that calls `UpdateMyProfile`. The page SHALL say that other people see the name on reviews and in chat.

#### Scenario: Display name: The buyer edits the name on the account page
- **WHEN** a buyer opens `/account/security`, saves a name, and then one that is refused
- **THEN** the form shows the stored name and the phone number, reports the success, and shows the refusal at the field with the typed value kept
- **VERIFIED BY**: `apps/buyer/src/features/account/ProfileBlock.test.tsx` `saves the display name and reports a refusal at the field`

#### Scenario: Display name: Sign-up works with and without a name
- **WHEN** a visitor signs up with a display name and another one without
- **THEN** `Register` receives the trimmed name in the first case and an empty one in the second
- **VERIFIED BY**: `apps/buyer/src/features/auth/actions.test.ts` `register sends the phone number and the optional display name`
