## MODIFIED Requirements

### Requirement: Admin moderation pages are admin-only

`/admin/listings` SHALL ask for `moderation.view`, `/admin/reports` for `report.view`, `/admin/reviews` for `review.view` and `/admin/cases` for `admin`. Each SHALL redirect a request with no session principal or token to login through `redirectGuestToLogin`, SHALL render a `Result status="403"` when the permission is missing, titled "Không có quyền" on the three moderation pages and "Cần tài khoản Quản trị" on `/admin/cases`, and SHALL NOT call the gateway in either case. A gateway `PermissionDenied` SHALL render the same 403 and `Unauthenticated` SHALL redirect to login.

#### Scenario: Moderation UI: Anonymous visitor is redirected to login
- **WHEN** a request with no session cookie opens `/admin/listings` or `/admin/reports`
- **THEN** the page redirects to `/login` with a return URL for the same page and `ListModerationQueue` and `ListReports` are called zero times
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `redirects an anonymous visitor to login`

#### Scenario: Moderation UI: Anonymous browser visit
- **WHEN** a visitor with no session opens `/admin/listings` in the browser
- **THEN** the browser lands on `/login`
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `redirects an anonymous visitor to login (Moderation UI: Anonymous visitor is redirected to login)`

#### Scenario: Moderation UI: Non-admin sees the 403 result
- **WHEN** a signed-in buyer opens `/admin/listings` or `/admin/cases`
- **THEN** the page renders status 403 with a "Quay lại trang chủ" link, and no moderation RPC is called
- **VERIFIED BY**: `apps/admin/src/app/admin/cases/page.test.tsx` `renders 403 for a non-admin`

#### Scenario: Moderation UI: A buyer opening the pages in the browser is refused
- **WHEN** a signed-in buyer opens `/admin/listings` in the browser
- **THEN** the page shows "Không có quyền" and no queue table
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `renders 403 for a non-admin without calling the gateway (Moderation UI: Non-admin sees the 403 result)`; `edge/gateway/internal/edge/policy_edge_test.go` `TestPolicyEdgeModerationAdminOnly`; `contexts/catalog/listing/internal/rpc/moderation_test.go` `TestListModerationQueueNonAdminDenied`

#### Scenario: Moderation UI: Gateway refusal is shown as the same 403
- **WHEN** the principal carries `moderation.view` but the gateway answers `PermissionDenied`
- **THEN** the page renders the 403 result "Không có quyền" and no table
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `renders 403 when the gateway denies`

#### Scenario: Moderation UI: Expired session is sent to login
- **WHEN** the gateway answers `Unauthenticated` for an admin principal
- **THEN** the page redirects to `/login`
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `redirects on gateway unauthenticated`

### Requirement: The queue lists pending listings oldest first

The queue view SHALL call `ListModerationQueue` once per render with `page.pageSize = 20` and the `cursor` from the URL, SHALL render the items in the returned order (oldest submission first) with title, seller id, price, submission time in Vietnam time (UTC+7, `YYYY-MM-DD HH:mm:ss`) and the screen flags, and SHALL render a "Trang sau" link only when the response `next_cursor` is non-empty. The link SHALL set `cursor` on `/admin/listings`. All values SHALL be rendered as text, never as HTML. An empty page SHALL show "Hàng chờ trống".

#### Scenario: Moderation UI: Rows show title, seller, price, submission time and flags
- **WHEN** the gateway returns one item titled "Thuốc lá lậu" by seller "s-1", price 120000, `submitted_at` 2026-10-05T17:00:00Z and the flags keyword `thuoc la` and AI reason `OTHER`
- **THEN** the page renders one row containing the title, "s-1", the formatted price, "2026-10-06 00:00:00", "Từ khóa: thuoc la" and "AI: Khác"
- **VERIFIED BY**: `apps/admin/src/features/admin/ModerationQueueView.test.tsx` `renders one row with flags and UTC+7 time`

#### Scenario: Moderation UI: Server order is kept and page size is 20
- **WHEN** an admin opens the queue with no cursor and the gateway returns three items with `submitted_at` ascending
- **THEN** the client sends `page.pageSize = 20` and `page.cursor = ""` and the rows appear in the returned order
- **VERIFIED BY**: `apps/admin/src/lib/gateway/moderation.test.ts` `sends page size 20 and keeps order`

#### Scenario: Moderation UI: Next link carries the cursor
- **WHEN** the response has `next_cursor = "20"` on `/admin/listings`
- **THEN** the "Trang sau" link href is `/admin/listings?cursor=20`, and with an empty `next_cursor` the page has no "Trang sau" link
- **VERIFIED BY**: `apps/admin/src/features/admin/ModerationQueueView.test.tsx` `next link hides on the last page`

#### Scenario: Moderation UI: Empty queue
- **WHEN** the gateway returns zero items
- **THEN** the page shows "Hàng chờ trống" and no table rows
- **VERIFIED BY**: `apps/admin/src/features/admin/ModerationQueueView.test.tsx` `shows the empty state`

#### Scenario: Moderation UI: Markup in a title or flag is shown as text
- **WHEN** an item title is `<script>alert(1)</script>`
- **THEN** the rendered DOM contains that string as text and zero `script` elements
- **VERIFIED BY**: `apps/admin/src/features/admin/ModerationQueueView.test.tsx` `escapes titles and flags`

#### Scenario: Moderation UI: Queue backend unavailable
- **WHEN** the gateway answers `Unavailable` or the call times out after 5 s
- **THEN** the page shows "Không tải được hàng chờ kiểm duyệt. Vui lòng thử lại sau." and the page keeps its heading
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `shows the unavailable state`

#### Scenario: Moderation UI: A flagged listing appears in the queue end to end
- **WHEN** a seller publishes a listing whose title contains the mock marker term and an admin opens `/admin/listings`
- **THEN** the queue lists that listing with a screen flag, and a clean listing published at the same time is not listed
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/admin_listing_moderation_ui.feature` `Moderation UI: Admin approves a flagged listing end to end`

### Requirement: The cases inbox has tabs and a report list

`/admin/cases` SHALL render one tab strip with the tabs disputes, which is the default and the fallback, and referral rewards. `/admin/reports` SHALL call `ListReports` once per render with the status filter from `?status=` (`OPEN`, `ACTIONED` or `DISMISSED`; default and fallback `OPEN`), `page.pageSize = 20` and the URL `cursor`, SHALL render reports in the returned order (oldest first) with listing id, reason label, note, reporter id, created time (UTC+7) and status, and SHALL render "Trang sau" only when `next_cursor` is non-empty. An empty page SHALL show "Không có báo cáo nào". A report whose listing no longer exists (the moderation call answers `NotFound`) SHALL show "Tin đăng đã bị gỡ".

#### Scenario: Moderation UI: Default tab is reports with status OPEN
- **WHEN** a member with `report.view` opens `/admin/reports` with no query
- **THEN** `ListReports` is called with status OPEN and `pageSize = 20`
- **VERIFIED BY**: `apps/admin/src/app/admin/reports/page.test.tsx` `defaults to the reports tab with OPEN`

#### Scenario: Moderation UI: Unknown tab or status falls back
- **WHEN** a member opens `/admin/reports?tab=evil&status=bogus`
- **THEN** the reports show with status filter OPEN and no error
- **VERIFIED BY**: `apps/admin/src/app/admin/reports/page.test.tsx` `falls back on unknown tab and status`

#### Scenario: Moderation UI: Status filter reloads the list
- **WHEN** an admin selects "Đã xử lý" in the status filter
- **THEN** the URL becomes `/admin/reports?status=ACTIONED` and `ListReports` is called with status ACTIONED
- **VERIFIED BY**: `apps/admin/src/features/admin/ReportsView.test.tsx` `status filter links keep the tab`

#### Scenario: Moderation UI: Report row shows reporter to the admin
- **WHEN** the gateway returns a report for listing "l-1" with reason `scam`, note "Giá quá rẻ", reporter "u-9", created 2026-10-05T17:00:00Z
- **THEN** the row shows "l-1", "Lừa đảo", "Giá quá rẻ", "u-9" and "2026-10-06 00:00:00"
- **VERIFIED BY**: `apps/admin/src/features/admin/ReportsView.test.tsx` `renders one report row`

#### Scenario: Moderation UI: Report note markup is shown as text
- **WHEN** a report note is `<img src=x onerror=alert(1)>`
- **THEN** the DOM contains it as text and zero `img` elements from the note
- **VERIFIED BY**: `apps/admin/src/features/admin/ReportsView.test.tsx` `escapes report notes`

#### Scenario: Moderation UI: Empty report list
- **WHEN** the gateway returns zero reports
- **THEN** the page shows "Không có báo cáo nào"
- **VERIFIED BY**: `apps/admin/src/features/admin/ReportsView.test.tsx` `shows the empty state`

#### Scenario: Moderation UI: Reports backend unavailable
- **WHEN** `ListReports` answers `Unavailable`
- **THEN** the page shows "Không tải được danh sách báo cáo. Vui lòng thử lại sau."
- **VERIFIED BY**: `apps/admin/src/app/admin/reports/page.test.tsx` `shows the reports unavailable state`

#### Scenario: Moderation UI: Removed listing is labelled
- **WHEN** an admin starts "Xử lý tin đăng" on a report and `ModerateListing` answers `NotFound`
- **THEN** the row shows "Tin đăng đã bị gỡ" and the close-report control stays available
- **VERIFIED BY**: `apps/admin/src/features/admin/ReportsView.test.tsx` `labels a removed listing`

### Requirement: Admin acts on a report and closes it

A report row SHALL offer "Xử lý tin đăng" (the reject / ban dialog of the queue, applied to the reported listing through `ModerateListing`) and "Đóng báo cáo". The close dialog SHALL require an outcome (`ACTIONED` or `DISMISSED`) and a trimmed note of 1 to 500 characters, SHALL call `ResolveReport` once, SHALL block a second submit while pending, and SHALL revalidate `/admin/reports` so a closed report leaves the `OPEN` filter. Closing SHALL be independent of moderating: neither call implies the other.

#### Scenario: Moderation UI: Close a report as actioned
- **WHEN** an admin closes a report with outcome "Đã xử lý" and the note "Đã khóa tin đăng"
- **THEN** one `ResolveReport` call with status ACTIONED and that note is sent, the toast "Đã đóng báo cáo." appears and the report leaves the OPEN list
- **VERIFIED BY**: `apps/admin/src/features/admin/reportActions.test.ts` `close sends one call and revalidates`

#### Scenario: Moderation UI: Close needs a note
- **WHEN** an admin submits the close dialog with an empty or whitespace note
- **THEN** the submit is blocked, no call is made and the dialog shows "Vui lòng nhập ghi chú xử lý."
- **VERIFIED BY**: `apps/admin/src/features/admin/CloseReportDialog.test.tsx` `blocks an empty note`

#### Scenario: Moderation UI: Close note length boundary
- **WHEN** the note has 500 characters, and then 501 characters
- **THEN** the 500-character note is sent and the 501-character note is blocked locally with no gateway call
- **VERIFIED BY**: `apps/admin/src/features/admin/reportActions.test.ts` `validates note length 1 to 500`

#### Scenario: Moderation UI: Dismiss a report
- **WHEN** an admin closes a report with outcome "Bác bỏ" and a note
- **THEN** one `ResolveReport` call with status DISMISSED is sent and the report appears under the "Đã bác bỏ" filter
- **VERIFIED BY**: `apps/admin/src/features/admin/reportActions.test.ts` `dismiss sends DISMISSED`

#### Scenario: Moderation UI: Close fails closed when audit is down
- **WHEN** `ResolveReport` answers `Unavailable`
- **THEN** the dialog shows the audit message and the report stays OPEN
- **VERIFIED BY**: `apps/admin/src/features/admin/reportActions.test.ts` `maps unavailable to the audit message`

#### Scenario: Moderation UI: Already-closed report
- **WHEN** `ResolveReport` answers `FailedPrecondition`
- **THEN** the dialog shows "Báo cáo này đã được xử lý." and the list is revalidated
- **VERIFIED BY**: `apps/admin/src/features/admin/reportActions.test.ts` `maps failed precondition`

#### Scenario: Moderation UI: A forged close by a non-admin is refused
- **WHEN** a non-admin session invokes the close server action and the gateway answers `PermissionDenied`
- **THEN** the action returns "Bạn không có quyền thực hiện thao tác này." and the report is unchanged
- **VERIFIED BY**: `apps/admin/src/features/admin/reportActions.test.ts` `maps permission denied`

#### Scenario: Moderation UI: Admin bans a reported listing and closes the report
- **WHEN** a buyer reports a published listing, an admin opens `/admin/cases`, uses "Xử lý tin đăng" with decision "Khóa" and then closes the report as "Đã xử lý" with a note
- **THEN** the listing is NOT_FOUND for an anonymous visitor and the report is listed under "Đã xử lý" and no longer under "Đang mở"
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/admin_cases_ui.feature` `Moderation UI: Admin bans a reported listing and closes the report`

#### Scenario: Moderation UI: Admin dismisses a report
- **WHEN** an admin closes an open report as "Bác bỏ" with a note
- **THEN** the report moves from "Đang mở" to "Đã bác bỏ" and the listing stays visible to an anonymous visitor
- **VERIFIED BY**: `apps/admin/src/features/admin/CloseReportDialog.test.tsx` `dismiss outcome is sent as dismissed (Moderation UI: Dismiss a report)`, `contexts/community/engagement/internal/rpc/reports_test.go` `TestResolveReportDismissed`

#### Scenario: Moderation UI: Closing a report fails closed when audit is down
- **WHEN** `audit` is stopped and an admin closes a report in the browser
- **THEN** the dialog shows the audit message and the report is still OPEN after `audit` restarts
- **VERIFIED BY**: `contexts/community/engagement/internal/engagement/report_test.go` `TestResolveReportAuditFailureFailsClosed`; `contexts/community/engagement/internal/upstream/audit_test.go` `TestAuditWriterTimeoutIsBounded`; `apps/admin/src/features/admin/reportActions.test.ts` `maps unavailable to the audit message`; `apps/admin/src/features/admin/CloseReportDialog.test.tsx` `shows a failure and stays open (Moderation UI: Close fails closed when audit is down)`

### Requirement: Admins read the reviews of a listing on /admin/reviews

The admin app SHALL have the page `/admin/reviews` and the menu item "Đánh giá". The page SHALL redirect a request without a session, or one the gateway answers with `Unauthenticated`, to login, SHALL render the `Result status="403"` titled "Cần tài khoản Quản trị" without the scope `admin`, and SHALL NOT call the gateway in either guard case. It SHALL offer a field for the listing id (`?listing=`) and a star filter (`?rating=`, 1 to 5, anything else means all) and SHALL call `ListReviews` only when a listing id is given, with 20 reviews per page (`?page=`, from 1; a page past the end shows the last page). A row SHALL show the public name of the author, the stars, the comment as text, a link per photo with an `http` or `https` address, whether the purchase is verified and the time in Vietnam. The page SHALL NOT show or log the reviewer id or the order id. Each report row of `/admin/cases` SHALL link to this page as "Xem đánh giá" with the reported listing id.

#### Scenario: Review moderation: The reviews of a listing are paged
- **WHEN** an admin opens `/admin/reviews?listing=l-1&rating=2&page=3` and 45 reviews match
- **THEN** `ListReviews` is asked for 20 reviews of `l-1` with 2 stars from the 41st on, and the page links keep the listing and the filter
- **VERIFIED BY**: `apps/admin/src/lib/gateway/reviews.test.ts` `asks for the 20 reviews of the page`, `apps/admin/src/features/admin/ReviewsView.test.tsx` `links the other pages with the listing and the filter`

#### Scenario: Review moderation: A page past the end shows the last page
- **WHEN** the last review of page 3 was hidden and the page is read again
- **THEN** the last page that still has reviews is shown
- **VERIFIED BY**: `apps/admin/src/lib/gateway/reviews.test.ts` `reads the last page when the asked page is past the end`

#### Scenario: Review moderation: No listing id asks for one
- **WHEN** an admin opens `/admin/reviews`
- **THEN** the page asks for a listing id and `ListReviews` is not called
- **VERIFIED BY**: `apps/admin/src/app/admin/reviews/page.test.tsx` `asks for a listing id before it reads anything`

#### Scenario: Review moderation: A listing without reviews
- **WHEN** no visible review matches
- **THEN** the page reads "Không có đánh giá nào."
- **VERIFIED BY**: `apps/admin/src/app/admin/reviews/page.test.tsx` `says that a listing has no review`

#### Scenario: Review moderation: A failed list is not an empty list
- **WHEN** `ListReviews` fails with `Unavailable`
- **THEN** the page shows "Không tải được danh sách đánh giá. Vui lòng thử lại sau." and not the empty text
- **VERIFIED BY**: `apps/admin/src/app/admin/reviews/page.test.tsx` `shows an error instead of an empty list when the list fails`

#### Scenario: Review moderation: Guests go to login
- **WHEN** a request without a session, or with an expired one, opens the page
- **THEN** it is redirected to login
- **VERIFIED BY**: `apps/admin/src/app/admin/reviews/page.test.tsx` `sends a guest and an expired session to the login`

#### Scenario: Review moderation: A caller without the admin scope sees no review
- **WHEN** a signed-in user without `review.view` opens the page
- **THEN** the 403 result is shown and `ListReviews` is not called
- **VERIFIED BY**: `apps/admin/src/app/admin/reviews/page.test.tsx` `reads no review without review.view`

#### Scenario: Review moderation: The reviewer id stays out of the page
- **WHEN** the gateway returns a review with a user id and an order id
- **THEN** neither is part of the data of the page
- **VERIFIED BY**: `apps/admin/src/lib/gateway/reviews.test.ts` `leaves out the reviewer id, the order id and unsafe photo addresses`

#### Scenario: Review moderation: A report leads to the reviews of its listing
- **WHEN** an admin sees a report on the listing `l-1`
- **THEN** the row has the link "Xem đánh giá" to `/admin/reviews?listing=l-1`
- **VERIFIED BY**: `apps/admin/src/features/admin/ReportsView.test.tsx` `links the reviews of the reported listing`

### Requirement: Admins hide a review on /admin/reviews

Each review row SHALL have the button "Ẩn", which opens the dialog "Ẩn đánh giá". The dialog SHALL say that the review can be shown again under "Đã ẩn" and SHALL require a reason of 1 to 500 characters after trimming, checked in the dialog and again in the server action. Confirming SHALL call `HideReview` once, also after a double click. On success the dialog SHALL close, the toast "Đã ẩn đánh giá." SHALL show and the list SHALL be read again. On an error the dialog SHALL stay open with a text that is not the backend's, and the review SHALL stay in the list. The server action SHALL take no role from the client and SHALL NOT log the reason.

#### Scenario: Review moderation: An admin hides a review of a reported listing
- **WHEN** a listing with verified reviews of 5, 3 and 1 stars is reported, and an admin follows "Xem đánh giá" from the report and hides the 1-star review with the reason "Spam quảng cáo"
- **THEN** the review leaves the admin list without a reload, the reviews API no longer returns it, the product page shows the other two reviews and the average 4.0 of 2, and the audit log holds one `review.hide` event with the admin, the reason and the listing
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/review_moderation.feature` `Review moderation: An admin hides a review of a reported listing`

#### Scenario: Review moderation: The hide dialog needs a reason
- **WHEN** an admin confirms the dialog with a reason that is empty or only spaces
- **THEN** the dialog shows "Vui lòng nhập lý do ẩn." and no request is sent; the server action refuses the same reason without a gateway call
- **VERIFIED BY**: `apps/admin/src/features/admin/ReviewsView.test.tsx` `does not hide without a reason`, `apps/admin/src/features/admin/reviewActions.test.ts` `refuses a reason outside 1 to 500 characters without a gateway call`

#### Scenario: Review moderation: The reason has at most 500 characters
- **WHEN** the reason has 500 characters, and then 501
- **THEN** the first is sent and the second shows "Lý do ẩn tối đa 500 ký tự." without a request
- **VERIFIED BY**: `apps/admin/src/features/admin/ReviewsView.test.tsx` `sends 500 characters and refuses 501`, `apps/admin/src/features/admin/reviewActions.test.ts` `refuses a reason outside 1 to 500 characters without a gateway call`

#### Scenario: Review moderation: A double click hides once
- **WHEN** an admin confirms twice while the call is in flight
- **THEN** one request is sent, and the dialog cannot be closed until it ends
- **VERIFIED BY**: `apps/admin/src/features/admin/ReviewsView.test.tsx` `sends one request while pending`

#### Scenario: Review moderation: A failed hide keeps the dialog open
- **WHEN** the gateway answers `NotFound`, `PermissionDenied` or `Unavailable` (the audit log is down)
- **THEN** the dialog stays open with "Đánh giá không còn tồn tại.", "Bạn không có quyền thực hiện thao tác này." or "Chưa ẩn được đánh giá. Vui lòng thử lại sau."
- **VERIFIED BY**: `apps/admin/src/features/admin/reviewActions.test.ts` `shows its own text when the gateway answers %s`, `apps/admin/src/features/admin/ReviewsView.test.tsx` `keeps the dialog open with the error and the reason`

#### Scenario: Review moderation: A forged hide is refused before the gateway
- **WHEN** the server action runs without a session, or without `review.hide`
- **THEN** it redirects to login, or answers "Bạn không có quyền thực hiện thao tác này.", and `HideReview` is not called
- **VERIFIED BY**: `apps/admin/src/features/admin/reviewActions.test.ts` `refuses a caller without review.hide`, `apps/admin/src/features/admin/reviewActions.test.ts` `sends a guest and an expired session to the login`

#### Scenario: Review moderation: The reason is not logged
- **WHEN** a hide succeeds or fails
- **THEN** the reason is in no console output
- **VERIFIED BY**: `apps/admin/src/features/admin/reviewActions.test.ts` `does not log the reason`
