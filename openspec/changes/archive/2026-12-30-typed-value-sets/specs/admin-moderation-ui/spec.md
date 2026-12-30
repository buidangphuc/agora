## MODIFIED Requirements

### Requirement: The queue lists pending listings oldest first

The queue view SHALL call `ListModerationQueue` once per render with `page.pageSize = 20` and the `cursor` from the URL, SHALL render the items in the returned order (oldest submission first) with title, seller id, price, submission time in Vietnam time (UTC+7, `YYYY-MM-DD HH:mm:ss`) and the screen flags, and SHALL render a "Trang sau" link only when the response `next_cursor` is non-empty. The link SHALL set `cursor` and keep `tab`. All values SHALL be rendered as text, never as HTML. An empty page SHALL show "Hàng chờ trống".

#### Scenario: Moderation UI: Rows show title, seller, price, submission time and flags
- **WHEN** the gateway returns one item titled "Thuốc lá lậu" by seller "s-1", price 120000, `submitted_at` 2026-10-05T17:00:00Z and the flags keyword `thuoc la` and AI reason `OTHER`
- **THEN** the page renders one row containing the title, "s-1", the formatted price, "2026-10-06 00:00:00", "Từ khóa: thuoc la" and "AI: Khác"
- **VERIFIED BY**: `apps/admin/src/features/admin/ModerationQueueView.test.tsx` `renders one row with flags and UTC+7 time`

#### Scenario: Moderation UI: Server order is kept and page size is 20
- **WHEN** an admin opens the queue with no cursor and the gateway returns three items with `submitted_at` ascending
- **THEN** the client sends `page.pageSize = 20` and `page.cursor = ""` and the rows appear in the returned order
- **VERIFIED BY**: `apps/admin/src/lib/gateway/moderation.test.ts` `sends page size 20 and keeps order`

#### Scenario: Moderation UI: Next link carries the cursor
- **WHEN** the response has `next_cursor = "20"` on `/admin/cases?tab=queue`
- **THEN** the "Trang sau" link href is `/admin/cases?tab=queue&cursor=20`, and with an empty `next_cursor` the page has no "Trang sau" link
- **VERIFIED BY**: `apps/admin/src/features/admin/ModerationQueueView.test.tsx` `next link keeps the tab and hides on the last page`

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
- **THEN** the page shows "Không tải được hàng chờ kiểm duyệt. Vui lòng thử lại sau." and the tab strip stays usable
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `shows the unavailable state`

#### Scenario: Moderation UI: A flagged listing appears in the queue end to end
- **WHEN** a seller publishes a listing whose title contains the mock marker term and an admin opens `/admin/listings`
- **THEN** the queue lists that listing with a screen flag, and a clean listing published at the same time is not listed
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/admin_listing_moderation_ui.feature` `Moderation UI: Admin approves a flagged listing end to end`

### Requirement: Admin decides a queued listing

Each queue row SHALL offer "Duyệt", "Từ chối" and "Khóa". "Duyệt" SHALL call `ModerateListing` with decision APPROVE. "Từ chối" and "Khóa" SHALL open a dialog that requires a reason code from the offered list (not `seller_enforcement`) and accepts an optional note of at most 500 characters, then call `ModerateListing` with decision REJECT or BAN. The service allows REJECT and BAN from `PENDING_REVIEW` or `PUBLISHED` and APPROVE only from `PENDING_REVIEW`; a REJECTED or BANNED listing cannot be reversed, so any refused transition is shown as the not-allowed message. The action SHALL send exactly one call per submit, SHALL block a second submit while pending, SHALL take no role or scope argument, SHALL revalidate the page on success so the row leaves the queue, and SHALL show a Vietnamese toast. A failure SHALL keep the row and SHALL never show `err.message`.

#### Scenario: Moderation UI: Approve publishes and removes the row
- **WHEN** an admin clicks "Duyệt" on a queued listing and the gateway answers OK
- **THEN** one `ModerateListing` call with decision APPROVE is sent, the toast "Đã duyệt tin đăng." appears and the row is gone after revalidation
- **VERIFIED BY**: `apps/admin/src/features/admin/moderationActions.test.ts` `approve sends one call and revalidates`

#### Scenario: Moderation UI: Reject needs a reason code
- **WHEN** an admin opens the "Từ chối" dialog and submits with no reason code
- **THEN** the submit is blocked, no gateway call is made and the dialog shows "Vui lòng chọn lý do."
- **VERIFIED BY**: `apps/admin/src/features/admin/ModerateDialog.test.tsx` `blocks submit without a reason code`

#### Scenario: Moderation UI: Reject sends reason and note
- **WHEN** an admin rejects with reason `counterfeit` and the note "Ảnh sản phẩm là hàng nhái"
- **THEN** the gateway receives decision REJECT, `reason = COUNTERFEIT` and that note, and the toast "Đã từ chối tin đăng." appears
- **VERIFIED BY**: `apps/admin/src/features/admin/moderationActions.test.ts` `reject sends reason and note`

#### Scenario: Moderation UI: Moderation note length boundary
- **WHEN** an admin types a note of 501 characters
- **THEN** the counter shows 500/500, the input accepts no more than 500 characters and the action rejects a 501-character note locally with no gateway call
- **VERIFIED BY**: `apps/admin/src/features/admin/ModerateDialog.test.tsx` `caps the note at 500 characters`

#### Scenario: Moderation UI: Ban removes the listing from the queue
- **WHEN** an admin bans a queued listing with reason `prohibited_item`
- **THEN** one `ModerateListing` call with decision BAN is sent, the toast "Đã khóa tin đăng." appears and the row leaves the queue
- **VERIFIED BY**: `apps/admin/src/features/admin/moderationActions.test.ts` `ban sends one call`

#### Scenario: Moderation UI: Moderation double submit is blocked
- **WHEN** an admin double-clicks the confirm button of a dialog while the first call is pending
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
- **WHEN** a non-admin session invokes the moderation server action directly and the gateway answers `PermissionDenied`
- **THEN** the action returns "Bạn không có quyền thực hiện thao tác này." and the listing status is unchanged
- **VERIFIED BY**: `apps/admin/src/features/admin/moderationActions.test.ts` `maps permission denied`

#### Scenario: Moderation UI: Admin approves a flagged listing end to end
- **WHEN** an admin clicks "Duyệt" on a flagged listing in `/admin/listings`
- **THEN** the row disappears and the listing opens on its product page for an anonymous visitor
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/admin_listing_moderation_ui.feature` `Moderation UI: Admin approves a flagged listing end to end`

#### Scenario: Moderation UI: Admin rejects a flagged listing and the seller sees the reason
- **WHEN** an admin rejects a flagged listing with reason `counterfeit` and a note
- **THEN** the row disappears, the listing is NOT_FOUND for an anonymous visitor, and the seller center shows the status "Bị từ chối" with the reason label and the note
- **VERIFIED BY**: `apps/admin/src/features/admin/ModerateDialog.test.tsx` `sends reason and note then toasts and closes (Moderation UI: Reject sends reason and note)`; `contexts/catalog/listing/internal/rpc/moderation_test.go` `TestModerateListingRejectResponse`; `contexts/catalog/listing/internal/rpc/listing_moderation_view_test.go` `TestGetListingOwnerSeesReasonNotFlags`; `contexts/catalog/listing/internal/rpc/moderation_test.go` `TestModerateListingRejectPublishedHidesFromAnonymous`; `apps/seller/src/features/listing/ModerationBanner.test.tsx` `shows the rejected reason and note`; `apps/seller/src/lib/gateway/listings.contract.test.ts` `getListing reads a generated Listing with moderation`; `contexts/catalog/listing/internal/rpc/listing_visibility_test.go` `TestGetListingVisibility`

#### Scenario: Moderation UI: Moderation fails closed when audit is down
- **WHEN** `audit` is stopped and an admin approves a flagged listing in the browser
- **THEN** the dialog or banner shows the audit message and, after `audit` restarts, the listing is still in the queue
- **VERIFIED BY**: `contexts/catalog/listing/internal/listing/moderation_test.go` `TestModerateAuditErrorUnavailableNoChange`
