# admin-moderation-ui Specification

## Purpose
Admin-only frontend pages for the listing moderation queue, the reports cases inbox and the reviews of a listing, where admins decide queued listings, act on reports and hide reviews.

## Requirements

### Requirement: Admin moderation pages are admin-only

`/admin/listings` SHALL ask for `moderation.view`, `/admin/reports` for `report.view` and `/admin/reviews` for `review.view`. Each SHALL redirect a request with no session principal or token to login through `redirectGuestToLogin`, SHALL render a `Result status="403"` when the permission is missing, titled "Không có quyền", and SHALL NOT call the gateway in either case. A gateway `PermissionDenied` SHALL render the same 403 and `Unauthenticated` SHALL redirect to login.

#### Scenario: Moderation UI: Anonymous visitor is redirected to login
- **WHEN** a request with no session cookie opens `/admin/listings` or `/admin/reports`
- **THEN** the page redirects to `/login` with a return URL for the same page and `ListModerationQueue` and `ListReports` are called zero times
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `redirects an anonymous visitor to login`

#### Scenario: Moderation UI: Anonymous browser visit
- **WHEN** a visitor with no session opens `/admin/listings` in the browser
- **THEN** the browser lands on `/login`
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `redirects an anonymous visitor to login (Moderation UI: Anonymous visitor is redirected to login)`

#### Scenario: Moderation UI: Non-admin sees the 403 result
- **WHEN** a signed-in buyer opens `/admin/listings`
- **THEN** the page renders status 403 with a "Quay lại trang chủ" link, and no moderation RPC is called
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `renders 403 for a non-admin without calling the gateway (Moderation UI: Non-admin sees the 403 result)`

#### Scenario: Moderation UI: A buyer opening the pages in the browser is refused
- **WHEN** a signed-in buyer opens `/admin/listings` in the browser
- **THEN** the page shows "Không có quyền" and no queue table
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `renders 403 for a non-admin without calling the gateway (Moderation UI: Non-admin sees the 403 result)`; `edge/gateway/internal/edge/policy_edge_test.go` `TestPolicyEdgeModerationAdminOnly`; `contexts/catalog/listing/internal/rpc/moderation_test.go` `TestListModerationQueueNonAdminDenied`

#### Scenario: Moderation UI: Gateway refusal is shown as the same 403
- **WHEN** the principal carries `moderation.view` but the gateway answers `PermissionDenied`
- **THEN** the page renders the 403 result "Không có quyền" and no table
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `renders 403 when the gateway denies`

#### Scenario: Moderation UI: Expired session is sent to login
- **WHEN** the gateway answers `Unauthenticated` for a signed-in moderator
- **THEN** the page redirects to `/login`
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `redirects on gateway unauthenticated`

### Requirement: The queue lists pending listings oldest first

The queue view SHALL call `ListModerationQueue` once per render with `page.pageSize = 20` and the `cursor` from the URL, SHALL render the items in the returned order (oldest submission first) with title, seller id, price, submission time in Vietnam time (UTC+7, `YYYY-MM-DD HH:mm:ss`) and the screen flags, and SHALL render a "Trang sau" link only when the response `next_cursor` is non-empty. The link SHALL set `cursor` on `/admin/listings`. All values SHALL be rendered as text, never as HTML. An empty page SHALL show "Hàng chờ trống".

#### Scenario: Moderation UI: Rows show title, seller, price, submission time and flags
- **WHEN** the gateway returns one item titled "Thuốc lá lậu" by seller "s-1", price 120000, `submitted_at` 2026-10-05T17:00:00Z and the flags keyword `thuoc la` and AI reason `OTHER`
- **THEN** the page renders one row containing the title, "s-1", the formatted price, "2026-10-06 00:00:00", "Từ khóa: thuoc la" and "AI: Khác"
- **VERIFIED BY**: `apps/admin/src/features/admin/ModerationQueueView.test.tsx` `renders one row with flags and UTC+7 time`

#### Scenario: Moderation UI: Server order is kept and page size is 20
- **WHEN** a moderator opens the queue with no cursor and the gateway returns three items with `submitted_at` ascending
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
- **WHEN** a seller publishes a listing whose title contains the mock marker term and a moderator opens `/admin/listings`
- **THEN** the queue lists that listing with a screen flag, and a clean listing published at the same time is not listed
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/admin_listing_moderation_ui.feature` `Moderation UI: Admin approves a flagged listing end to end`

### Requirement: Admin decides a queued listing

Each queue row SHALL offer "Duyệt", "Từ chối" and "Khóa". "Duyệt" SHALL ask in the confirm dialog and on "Xác nhận duyệt" call `ModerateListing` with decision APPROVE. "Từ chối" and "Khóa" SHALL open a dialog that requires a reason code from the offered list (not `seller_enforcement`) and accepts an optional note of at most 500 characters, then call `ModerateListing` with decision REJECT or BAN. The service allows REJECT and BAN from `PENDING_REVIEW` or `PUBLISHED` and APPROVE only from `PENDING_REVIEW`; a REJECTED or BANNED listing cannot be reversed, so any refused transition is shown as the not-allowed message. The action SHALL send exactly one call per submit, SHALL block a second submit while pending, SHALL take no role or scope argument, SHALL revalidate the page on success so the row leaves the queue, and SHALL show a Vietnamese toast. A failure SHALL keep the row and SHALL never show `err.message`.

#### Scenario: Moderation UI: Approve publishes and removes the row
- **WHEN** a moderator clicks "Duyệt" on a queued listing, confirms, and the gateway answers OK
- **THEN** one `ModerateListing` call with decision APPROVE is sent, the toast "Đã duyệt tin đăng." appears and the row is gone after revalidation
- **VERIFIED BY**: `apps/admin/src/features/admin/moderationActions.test.ts` `approve sends one call and revalidates`

#### Scenario: Moderation UI: Reject needs a reason code
- **WHEN** a moderator opens the "Từ chối" dialog and submits with no reason code
- **THEN** the confirmation is disabled and no gateway call is made
- **VERIFIED BY**: `apps/admin/src/features/admin/ModerateDialog.test.tsx` `blocks submit without a reason code`

#### Scenario: Moderation UI: Reject sends reason and note
- **WHEN** a moderator rejects with reason `counterfeit` and the note "Ảnh sản phẩm là hàng nhái"
- **THEN** the gateway receives decision REJECT, `reason = COUNTERFEIT` and that note, and the toast "Đã từ chối tin đăng." appears
- **VERIFIED BY**: `apps/admin/src/features/admin/moderationActions.test.ts` `reject sends reason and note`

#### Scenario: Moderation UI: Moderation note length boundary
- **WHEN** a moderator types a note of 501 characters
- **THEN** the counter shows 500/500, the input accepts no more than 500 characters and the action rejects a 501-character note locally with no gateway call
- **VERIFIED BY**: `apps/admin/src/features/admin/ModerateDialog.test.tsx` `caps the note at 500 characters`

#### Scenario: Moderation UI: Ban removes the listing from the queue
- **WHEN** a moderator bans a queued listing with reason `prohibited_item`
- **THEN** one `ModerateListing` call with decision BAN is sent, the toast "Đã khóa tin đăng." appears and the row leaves the queue
- **VERIFIED BY**: `apps/admin/src/features/admin/moderationActions.test.ts` `ban sends one call`

#### Scenario: Moderation UI: Moderation double submit is blocked
- **WHEN** a moderator double-clicks the confirm button of a dialog while the first call is pending
- **THEN** exactly one `ModerateListing` call is made and the button shows its pending state
- **VERIFIED BY**: `apps/admin/src/features/admin/ModerateDialog.test.tsx` `pending state blocks a double submit`

#### Scenario: Moderation UI: Audit unavailable leaves the row
- **WHEN** the gateway answers `Unavailable` because `audit` is down
- **THEN** the dialog shows "Chưa ghi được nhật ký kiểm toán nên thao tác chưa được thực hiện. Vui lòng thử lại sau.", the row stays in the queue and no toast of success appears
- **VERIFIED BY**: `apps/admin/src/features/admin/moderationActions.test.ts` `maps unavailable to the audit message`

#### Scenario: Moderation UI: Not-allowed transition is explained
- **WHEN** the gateway answers `FailedPrecondition` for the decision
- **THEN** the dialog shows "Trạng thái hiện tại của tin đăng không cho phép thao tác này." and the row is not removed by the client
- **VERIFIED BY**: `apps/admin/src/features/admin/moderationActions.test.ts` `maps failed precondition`

#### Scenario: Moderation UI: Listing is gone
- **WHEN** the gateway answers `NotFound`
- **THEN** the dialog shows "Tin đăng không còn tồn tại."
- **VERIFIED BY**: `apps/admin/src/features/admin/moderationActions.test.ts` `maps not found`

#### Scenario: Moderation UI: A forged action by a non-admin is refused
- **WHEN** a session without `moderation.decide` invokes the moderation server action directly and the gateway answers `PermissionDenied`
- **THEN** the action returns "Bạn không có quyền thực hiện thao tác này." and the listing status is unchanged
- **VERIFIED BY**: `apps/admin/src/features/admin/moderationActions.test.ts` `maps permission denied`

#### Scenario: Moderation UI: Admin approves a flagged listing end to end
- **WHEN** a moderator clicks "Duyệt" on a flagged listing in `/admin/listings`
- **THEN** the row disappears and the listing opens on its product page for an anonymous visitor
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/admin_listing_moderation_ui.feature` `Moderation UI: Admin approves a flagged listing end to end`

#### Scenario: Moderation UI: Admin rejects a flagged listing and the seller sees the reason
- **WHEN** a moderator rejects a flagged listing with reason `counterfeit` and a note
- **THEN** the row disappears, the listing is NOT_FOUND for an anonymous visitor, and the seller center shows the status "Bị từ chối" with the reason label and the note
- **VERIFIED BY**: `apps/admin/src/features/admin/ModerateDialog.test.tsx` `sends reason and note then toasts and closes (Moderation UI: Reject sends reason and note)`; `contexts/catalog/listing/internal/rpc/moderation_test.go` `TestModerateListingRejectResponse`; `contexts/catalog/listing/internal/rpc/listing_moderation_view_test.go` `TestGetListingOwnerSeesReasonNotFlags`; `contexts/catalog/listing/internal/rpc/moderation_test.go` `TestModerateListingRejectPublishedHidesFromAnonymous`; `apps/seller/src/features/listing/ModerationBanner.test.tsx` `shows the rejected reason and note`; `apps/seller/src/lib/gateway/listings.contract.test.ts` `getListing reads a generated Listing with moderation`; `contexts/catalog/listing/internal/rpc/listing_visibility_test.go` `TestGetListingVisibility`

#### Scenario: Moderation UI: Moderation fails closed when audit is down
- **WHEN** `audit` is stopped and a moderator approves a flagged listing in the browser
- **THEN** the dialog or banner shows the audit message and, after `audit` restarts, the listing is still in the queue
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/moderation_test.go` `TestModerateAuditErrorUnavailableNoChange`

### Requirement: The report page lists reports oldest first

`/admin/reports` SHALL call `ListReports` once per render with the status filter from `?status=` (`OPEN`, `ACTIONED` or `DISMISSED`; default and fallback `OPEN`), `page.pageSize = 20` and the URL `cursor`, SHALL render reports in the returned order (oldest first) with listing id, reason label, note, reporter id, created time (UTC+7) and status, and SHALL render "Trang sau" only when `next_cursor` is non-empty. An empty page SHALL show "Không có báo cáo nào". A report whose listing no longer exists (the moderation call answers `NotFound`) SHALL show "Tin đăng đã bị gỡ".

#### Scenario: Moderation UI: Default tab is reports with status OPEN
- **WHEN** a member with `report.view` opens `/admin/reports` with no query
- **THEN** `ListReports` is called with status OPEN and `pageSize = 20`
- **VERIFIED BY**: `apps/admin/src/app/admin/reports/page.test.tsx` `defaults to the reports tab with OPEN`

#### Scenario: Moderation UI: Unknown tab or status falls back
- **WHEN** a member opens `/admin/reports?tab=evil&status=bogus`
- **THEN** the reports show with status filter OPEN and no error
- **VERIFIED BY**: `apps/admin/src/app/admin/reports/page.test.tsx` `falls back on unknown tab and status`

#### Scenario: Moderation UI: Status filter reloads the list
- **WHEN** a moderator selects "Đã xử lý" in the status filter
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
- **WHEN** a moderator starts "Xử lý tin đăng" on a report and `ModerateListing` answers `NotFound`
- **THEN** the row shows "Tin đăng đã bị gỡ" and the close-report control stays available
- **VERIFIED BY**: `apps/admin/src/features/admin/ReportsView.test.tsx` `labels a removed listing`

### Requirement: Admin acts on a report and closes it

A report row SHALL offer "Xử lý tin đăng" (the reject / ban dialog of the queue, applied to the reported listing through `ModerateListing`) and "Đóng báo cáo". The close dialog SHALL require an outcome (`ACTIONED` or `DISMISSED`) and a trimmed note of 1 to 500 characters, SHALL call `ResolveReport` once, SHALL block a second submit while pending, and SHALL revalidate `/admin/reports` so a closed report leaves the `OPEN` filter. Closing SHALL be independent of moderating: neither call implies the other.

#### Scenario: Moderation UI: Close a report as actioned
- **WHEN** a moderator closes a report with outcome "Đã xử lý" and the note "Đã khóa tin đăng"
- **THEN** one `ResolveReport` call with status ACTIONED and that note is sent, the toast "Đã đóng báo cáo." appears and the report leaves the OPEN list
- **VERIFIED BY**: `apps/admin/src/features/admin/reportActions.test.ts` `close sends one call and revalidates`

#### Scenario: Moderation UI: Close needs a note
- **WHEN** a moderator submits the close dialog with an empty or whitespace note
- **THEN** the submit is blocked, no call is made and the dialog shows "Vui lòng nhập ghi chú xử lý."
- **VERIFIED BY**: `apps/admin/src/features/admin/CloseReportDialog.test.tsx` `blocks an empty note`

#### Scenario: Moderation UI: Close note length boundary
- **WHEN** the note has 500 characters, and then 501 characters
- **THEN** the 500-character note is sent and the 501-character note is blocked locally with no gateway call
- **VERIFIED BY**: `apps/admin/src/features/admin/reportActions.test.ts` `validates note length 1 to 500`

#### Scenario: Moderation UI: Dismiss a report
- **WHEN** a moderator closes a report with outcome "Đã bác bỏ" and a note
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
- **WHEN** a buyer reports a published listing, a moderator opens `/admin/reports`, uses "Xử lý tin đăng" with decision "Khóa" and then closes the report as "Đã xử lý" with a note
- **THEN** the listing is NOT_FOUND for an anonymous visitor and the report is listed under "Đã xử lý" and no longer under "Đang mở"
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/admin_cases_ui.feature` `Moderation UI: Admin bans a reported listing and closes the report`

#### Scenario: Moderation UI: Admin dismisses a report
- **WHEN** a moderator closes an open report as "Đã bác bỏ" with a note
- **THEN** the report moves from "Đang mở" to "Đã bác bỏ" and the listing stays visible to an anonymous visitor
- **VERIFIED BY**: `apps/admin/src/features/admin/CloseReportDialog.test.tsx` `dismiss outcome is sent as dismissed (Moderation UI: Dismiss a report)`, `contexts/community/engagement/internal/rpc/reports_test.go` `TestResolveReportDismissed`

#### Scenario: Moderation UI: Closing a report fails closed when audit is down
- **WHEN** `audit` is stopped and a moderator closes a report in the browser
- **THEN** the dialog shows the audit message and the report is still OPEN after `audit` restarts
- **VERIFIED BY**: `contexts/community/engagement/internal/engagement/report_test.go` `TestResolveReportAuditFailureFailsClosed`; `contexts/community/engagement/internal/upstream/audit_test.go` `TestAuditWriterTimeoutIsBounded`; `apps/admin/src/features/admin/reportActions.test.ts` `maps unavailable to the audit message`; `apps/admin/src/features/admin/CloseReportDialog.test.tsx` `shows a failure and stays open (Moderation UI: Close fails closed when audit is down)`

### Requirement: Admin entry links

The admin app's cockpit page SHALL link to `/admin/listings` ("Kiểm duyệt tin đăng") with `moderation.view`,
`/admin/reports` ("Báo cáo vi phạm") with `report.view`, `/admin/disputes` ("Khiếu nại") with `dispute.view` and `/admin/referrals` ("Thưởng giới thiệu") with `referral.view`, using internal `next/link`. The buyer app (`ConsumerShell`) SHALL NOT render admin links:
admin pages are served only by the admin app at `ADMIN_BASE_URL`. A signed-in user without the right of a page who
opens its link on the admin app SHALL see a "Không có quyền" page instead of the admin page.

#### Scenario: Moderation UI: Admin reaches the pages from the cockpit
- **WHEN** the owner opens `/admin/cockpit`
- **THEN** its links lead to the listing queue, the reports, the disputes and the held rewards
- **VERIFIED BY**: `apps/admin/src/features/admin/Cockpit.test.tsx` `shows the moderation links (Moderation UI: Cockpit shows both links)`

#### Scenario: Moderation UI: Cockpit shows both links
- **WHEN** the cockpit view is rendered with both moderation permissions, and then without them
- **THEN** the first contains links to `/admin/listings` and `/admin/referrals`, and the second no link to `/admin/listings` or `/admin/reports`
- **VERIFIED BY**: `apps/admin/src/features/admin/Cockpit.test.tsx` `shows the moderation links`, `apps/admin/src/features/admin/Cockpit.test.tsx` `links a moderation page only with its permission`

#### Scenario: Moderation UI: A non-admin following an admin link is refused
- **WHEN** a signed-in buyer opens the admin link `/admin/reports` on the admin app
- **THEN** the page shows "Không có quyền" and no report table, because a principal without the right of the page is refused before any call
- **VERIFIED BY**: `apps/admin/src/app/admin/reports/page.test.tsx` `refuses a member without report.view before a call`; `apps/admin/src/app/admin/layout.test.tsx` `shows Không có quyền to a signed-in user without the admin scope`

### Requirement: Assistant replies appear in the moderation queue as an ordinary item type

`/admin/listings` SHALL merge the items of `EvalAdminService.ListReviewItems` (`ReviewItem`: item id, question, answer,
cards, created_at) into the queue view next to listings, as the item type "Trả lời trợ lý", showing the reply text and the
cards (title, price, currency, image) the reply cited. Each row SHALL offer "Duyệt" and "Từ chối" calling
`EvalAdminService.ResolveReviewItem`: "Duyệt" sends `VERDICT_PASS` with no reason; "Từ chối" opens a dialog with a reason code
of the reject list and, on confirmation, sends `VERDICT_FAIL` with that code and the note, at most 500 Unicode code points.
A missing code, and "Khác" with a blank note, SHALL be refused before calling. A failed read of the replies SHALL keep their
cursor in the next link, and replies that failed on the first page SHALL be read from the start on the next one. The visible text SHALL NOT contain the words eval, label, judge,
guard, "AI quality", pass or fail (whole words, case-insensitive, visible text only, not attributes or class names), and
SHALL NOT show the trace source, arm, model or guard verdict. The review items SHALL be requested and shown only with `eval.admin`. The merge SHALL happen in the UI; the listing queue stays
listing-only and listing rows and decisions behave as before.

Pagination: the UI SHALL request review items with `page_size` 20 and the `page_token` that belongs to the current queue
page, and SHALL merge only the review items of that one page into that page's rows. The review `next_page_token` is carried
in the queue page's next link; the next link is offered when either the listing page or the review page has a successor.
A page for which the review source has no more items shows listings only, and a page for which the listings are exhausted
shows review items only.

#### Scenario: Moderation UI: A reply appears as an item next to listings
- **WHEN** `ListModerationQueue` returns one listing and `ListReviewItems` returns one assistant reply with two cards
- **THEN** the page renders two rows, one typed "Trả lời trợ lý" with the two cards, and the forbidden-words search (eval, label, judge, guard, "AI quality", pass, fail) of the visible text finds 0 matches
- **VERIFIED BY**: `apps/admin/src/features/admin/ModerationQueueView.test.tsx` `renders assistant replies as an ordinary item type`

#### Scenario: Moderation UI: Forbidden words match whole words only
- **WHEN** the queue renders a listing titled "Passport holder" next to an assistant reply
- **THEN** the forbidden-words check reports 0 matches, because "Passport" is not the whole word "pass", while a probe text "Pass" in the same page is reported as 1 match
- **VERIFIED BY**: `apps/admin/src/features/admin/ModerationQueueView.test.tsx` `matches forbidden words as whole words in visible text`

#### Scenario: Moderation UI: Approve resolves the reply as a pass
- **WHEN** the moderator clicks "Duyệt" on an assistant reply
- **THEN** `ResolveReviewItem` is called once with that item id, `VERDICT_PASS` and an empty reason, and the row leaves the queue
- **VERIFIED BY**: `apps/admin/src/features/admin/reviewItemActions.test.ts` `approves a reply as a pass`

#### Scenario: Moderation UI: Reject with a reason resolves the reply as a fail
- **WHEN** the moderator clicks "Từ chối", picks "Sai thông tin" in "Lý do" and confirms
- **THEN** `ResolveReviewItem` is called once with that item id, `VERDICT_FAIL` and that code, and the row leaves the queue
- **VERIFIED BY**: `apps/admin/src/features/admin/reviewItemActions.test.ts` `rejects a reply with a reason`

#### Scenario: Moderation UI: Reject without a reason is refused
- **WHEN** the moderator clicks "Từ chối" and has no code, or "Khác" with a blank note
- **THEN** the confirmation is disabled and `ResolveReviewItem` is called 0 times
- **VERIFIED BY**: `apps/admin/src/features/admin/reviewItemActions.test.ts` `refuses a reject with the code %j`, `refuses Khác without a note %j`

#### Scenario: Moderation UI: The reason is capped at 2000 code points
- **WHEN** a moderator rejects with a note of 501 code points, then with one of exactly 500
- **THEN** the first shows an error and `ResolveReviewItem` is called 0 times for it, and the second calls it once
- **VERIFIED BY**: `apps/admin/src/features/admin/reviewItemActions.test.ts` `caps the note at 500 code points`

#### Scenario: Moderation UI: A failing review list does not break the listing queue
- **WHEN** `ListReviewItems` fails with an unavailable error and `ListModerationQueue` succeeds
- **THEN** the listing rows render, no assistant rows appear, and the shared error state says that the assistant replies were not read and offers "Thử lại"
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `keeps listings when review items fail`

#### Scenario: Moderation UI: Unread replies do not make an empty queue
- **WHEN** `ListReviewItems` fails and the queue page has no listing rows, on the first page or on a page of replies only
- **THEN** the shared error state with "Thử lại" is shown and the page does not say that the queue is empty
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `does not call the queue empty when the answers were not read`; `apps/admin/src/app/admin/listings/page.test.tsx` `offers a retry on a later page of answers only`

#### Scenario: Moderation UI: Unread replies are read on the next page
- **WHEN** `ListReviewItems` fails on the first page or on a later one and the member follows "Trang sau"
- **THEN** the replies of that cursor are asked for again, from the start when the first page failed
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `reads the answers again after a failure on %s`

#### Scenario: Moderation UI: A reply already resolved elsewhere is dropped
- **WHEN** `ResolveReviewItem` answers `FailedPrecondition` (already resolved) or not found
- **THEN** the row leaves the queue with the message "Mục đã được xử lý" and no other row changes
- **VERIFIED BY**: `apps/admin/src/features/admin/reviewItemActions.test.ts` `drops an already resolved reply`

#### Scenario: Moderation UI: An empty review list changes nothing
- **WHEN** `ListReviewItems` returns zero items
- **THEN** the page renders exactly as before this change
- **VERIFIED BY**: `apps/admin/src/features/admin/ModerationQueueView.test.tsx` `renders unchanged without review items`

#### Scenario: Moderation UI: Review items are requested 20 at a time
- **WHEN** a moderator with `eval.admin` opens the first queue page
- **THEN** `ListReviewItems` is called once with `page_size` 20 and no `page_token`
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `requests review items with page size 20`

#### Scenario: Moderation UI: Only the current page's review items are merged
- **WHEN** the first page returns 20 review items with a `next_page_token` and the moderator follows the next link
- **THEN** the second request carries that `page_token`, the second page shows only the items it returned (none of the first page's 20), and the first page showed exactly its own 20
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `merges only the current page of review items`

#### Scenario: Moderation UI: Review pages outlast the listing pages
- **WHEN** the listing queue has one page and `ListReviewItems` returns a `next_page_token` on page 1
- **THEN** the next link is offered, and page 2 shows review items only with no listing rows; with no review token and no listing successor the next link is absent
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `offers next when only reviews continue`

#### Scenario: Moderation UI: A labeler or non-admin never sees review items
- **WHEN** an account without `eval.admin` opens `/admin/listings`
- **THEN** no assistant reply is shown and `ListReviewItems` and `ResolveReviewItem` are called zero times
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `does not call review items for a non-admin`, `apps/admin/src/app/admin/listings/page.test.tsx` `loads the answers of the assistant only with eval.admin`

#### Scenario: Moderation UI: A moderator resolves an assistant reply in the browser
- **WHEN** a moderator opens `/admin/listings` with a pending assistant reply, approves it, and rejects a second one with a reason
- **THEN** both items disappear from the queue and the page text never contained eval wording
- **VERIFIED BY**: `apps/admin/src/features/admin/ModerationQueueView.test.tsx` `renders assistant replies as an ordinary item type (Moderation UI: A reply appears as an item next to listings)`; `apps/admin/src/features/admin/ModerationQueueView.test.tsx` `matches forbidden words as whole words in visible text (Moderation UI: Forbidden words match whole words only)`; `apps/admin/src/features/admin/ModerationQueueView.test.tsx` `approves a reply and the row leaves the queue (Moderation UI: Approve resolves the reply as a pass)`; `apps/admin/src/features/admin/ModerationQueueView.test.tsx` `rejects a reply with a reason (Moderation UI: Reject with a reason resolves the reply as a fail)`; `contexts/ai/eval/internal/rpc/review_test.go` `TestResolveApproveAndRejectMapToPassAndFail_ER03`; `contexts/ai/eval/internal/rpc/review_test.go` `TestReviewRPCsNeedAdminScope_ER06`; `apps/admin/src/lib/gateway/eval.contract.test.ts` `listReviewItems reads a generated response`

### Requirement: Admins read the reviews of a listing on /admin/reviews

The admin app SHALL have the page `/admin/reviews` and the menu item "Đánh giá". The page SHALL redirect a request without a session, or one the gateway answers with `Unauthenticated`, to login, SHALL render the `Result status="403"` titled "Không có quyền" without `review.view`, and SHALL NOT call the gateway in either guard case. It SHALL offer a field for the listing id (`?listing=`) and a star filter (`?rating=`, 1 to 5, anything else means all) and SHALL call `ListReviews` only when a listing id is given, with 20 reviews per page (`?page=`, from 1; a page past the end shows the last page). A row SHALL show the public name of the author, the stars, the comment as text, a link per photo with an `http` or `https` address, whether the purchase is verified and the time in Vietnam. The page SHALL NOT show or log the reviewer id or the order id. Each report row of `/admin/reports` SHALL link to this page as "Xem đánh giá" with the reported listing id, only for a principal with `review.view`.

#### Scenario: Review moderation: The reviews of a listing are paged
- **WHEN** a moderator opens `/admin/reviews?listing=l-1&rating=2&page=3` and 45 reviews match
- **THEN** `ListReviews` is asked for 20 reviews of `l-1` with 2 stars from the 41st on, and the page links keep the listing and the filter
- **VERIFIED BY**: `apps/admin/src/lib/gateway/reviews.test.ts` `asks for the 20 reviews of the page`, `apps/admin/src/features/admin/ReviewsView.test.tsx` `links the other pages with the listing and the filter`

#### Scenario: Review moderation: A page past the end shows the last page
- **WHEN** the last review of page 3 was hidden and the page is read again
- **THEN** the last page that still has reviews is shown
- **VERIFIED BY**: `apps/admin/src/lib/gateway/reviews.test.ts` `reads the last page when the asked page is past the end`

#### Scenario: Review moderation: No listing id asks for one
- **WHEN** a moderator opens `/admin/reviews`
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
- **WHEN** a moderator sees a report on the listing `l-1`
- **THEN** the row has the link "Xem đánh giá" to `/admin/reviews?listing=l-1`
- **VERIFIED BY**: `apps/admin/src/features/admin/ReportsView.test.tsx` `links the reviews of the reported listing`

### Requirement: Admins hide a review on /admin/reviews

Each review row SHALL have the button "Ẩn", which opens the dialog "Ẩn đánh giá". The dialog SHALL say that the review can be shown again under "Đã ẩn" and SHALL require a reason code of the hide list and, for "Khác", a note; the note has at most 500 characters. Both are checked in the dialog and again in the server action. Confirming SHALL call `HideReview` once, also after a double click. On success the dialog SHALL close, the toast "Đã ẩn đánh giá." SHALL show and the list SHALL be read again. On an error the dialog SHALL stay open with a text that is not the backend's, and the review SHALL stay in the list. The server action SHALL take no role from the client and SHALL NOT log the reason.

#### Scenario: Review moderation: An admin hides a review of a reported listing
- **WHEN** a listing with verified reviews of 5, 3 and 1 stars is reported, and a moderator follows "Xem đánh giá" from the report and hides the 1-star review with the reason "Spam quảng cáo"
- **THEN** the review leaves the list without a reload, the reviews API no longer returns it, the product page shows the other two reviews and the average 4.0 of 2, and the audit log holds one `review.hide` event with the admin, the reason and the listing
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/review_moderation.feature` `Review moderation: An admin hides a review of a reported listing`

#### Scenario: Review moderation: The hide dialog needs a reason
- **WHEN** no code is chosen, or "Khác" has a note that is empty or only spaces
- **THEN** the confirmation is disabled and no request is sent; the server action refuses the same input without a gateway call
- **VERIFIED BY**: `apps/admin/src/features/admin/ReviewsView.test.tsx` `does not hide without a reason`, `apps/admin/src/features/admin/reviewActions.test.ts` `refuses a reason outside 1 to 500 characters without a gateway call`

#### Scenario: Review moderation: The reason has at most 500 characters
- **WHEN** a note of 501 characters is typed, and an action gets such a note
- **THEN** the field keeps 500 characters, and the action answers "Ghi chú tối đa 500 ký tự." without a call
- **VERIFIED BY**: `apps/admin/src/features/admin/ReviewsView.test.tsx` `cuts the note at 500 characters`, `apps/admin/src/features/admin/reviewActions.test.ts` `refuses a reason outside 1 to 500 characters without a gateway call`

#### Scenario: Review moderation: A double click hides once
- **WHEN** a moderator confirms twice while the call is in flight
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

### Requirement: Admins show a hidden review again on /admin/reviews
`/admin/reviews` SHALL have the views "Đang hiện" and "Đã ẩn" (`?view=hidden`) once a listing is chosen. "Đã ẩn" SHALL list the hidden reviews with the time and the reason of the hide, without a star filter. Each row SHALL have the button "Hiện lại", which opens the dialog "Hiện lại đánh giá" with a reason code of the show list, under the same rules as the hide dialog. On success the toast "Đã hiện lại đánh giá." SHALL show and the list SHALL be read again.

#### Scenario: Review moderation: An admin shows a hidden review again
- **WHEN** a listing has verified reviews of 5, 3 and 1 stars, and a moderator hides the 1-star review and shows it again from "Đã ẩn"
- **THEN** the hidden view is empty, the product page shows the three reviews and the average 3.0 of 3, and the audit log holds one `review.unhide` event with the reason
- **VERIFIED BY**: `e2e/tests/e2e/features/admin/review_moderation.feature` `Review moderation: An admin shows a hidden review again`

#### Scenario: Review moderation: The hidden view shows when and why
- **WHEN** a moderator opens `?view=hidden` for a listing
- **THEN** the hidden reviews are listed with time and reason, "Hiện lại" replaces "Ẩn", and the page links keep the view
- **VERIFIED BY**: `apps/admin/src/features/admin/ReviewsView.test.tsx` `lists the hidden reviews with the time and the reason`, `apps/admin/src/app/admin/reviews/page.test.tsx` `reads the hidden reviews in the hidden view`

#### Scenario: Review moderation: Showing again needs a reason
- **WHEN** no code is chosen, "Khác" has no note, or an action gets a note of 501 characters
- **THEN** the confirmation is disabled or the action refuses, and no call is made
- **VERIFIED BY**: `apps/admin/src/features/admin/ReviewsView.test.tsx` `does not show a review again without a reason`, `apps/admin/src/features/admin/reviewActions.test.ts` `refuses to show again without a valid reason`

#### Scenario: Review moderation: A failed or forbidden unhide keeps the review hidden
- **WHEN** the caller lacks `review.hide`, or the gateway refuses or is down
- **THEN** the action answers with its own text, does not log the reason, and the dialog stays open
- **VERIFIED BY**: `apps/admin/src/features/admin/reviewActions.test.ts` `answers a failed unhide with its own text`
