## MODIFIED Requirements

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
