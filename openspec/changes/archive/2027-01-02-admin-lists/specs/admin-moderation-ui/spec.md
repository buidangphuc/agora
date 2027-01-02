## MODIFIED Requirements

### Requirement: Assistant replies appear in the moderation queue as an ordinary item type

`/admin/listings` SHALL merge the items of `EvalAdminService.ListReviewItems` (`ReviewItem`: item id, question, answer,
cards, created_at) into the queue view next to listings, as the item type "Trả lời trợ lý", showing the reply text and the
cards (title, price, currency, image) the reply cited. Each row SHALL offer "Duyệt" and "Từ chối" calling
`EvalAdminService.ResolveReviewItem`: "Duyệt" sends `VERDICT_PASS` with no reason; "Từ chối" reveals a required field
"Lý do" and, on confirmation, sends `VERDICT_FAIL` with that reason, at most 2000 Unicode code points. A blank or
whitespace-only reason SHALL be refused before calling. The visible text SHALL NOT contain the words eval, label, judge,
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
- **WHEN** the moderator clicks "Từ chối", types the reason "Sai thông tin sản phẩm" in "Lý do" and confirms
- **THEN** `ResolveReviewItem` is called once with that item id, `VERDICT_FAIL` and that reason, and the row leaves the queue
- **VERIFIED BY**: `apps/admin/src/features/admin/reviewItemActions.test.ts` `rejects a reply with a reason`

#### Scenario: Moderation UI: Reject without a reason is refused
- **WHEN** the moderator clicks "Từ chối" and confirms with an empty or whitespace-only "Lý do"
- **THEN** the row shows "Cần nhập lý do" and `ResolveReviewItem` is called 0 times
- **VERIFIED BY**: `apps/admin/src/features/admin/reviewItemActions.test.ts` `refuses a reject without a reason`

#### Scenario: Moderation UI: The reason is capped at 2000 code points
- **WHEN** the moderator rejects with a reason of 2001 code points, then with a reason of exactly 2000
- **THEN** the first shows an error and `ResolveReviewItem` is called 0 times for it, and the second calls it once with the 2000-code-point reason
- **VERIFIED BY**: `apps/admin/src/features/admin/reviewItemActions.test.ts` `caps the reason at 2000 code points`

#### Scenario: Moderation UI: A failing review list does not break the listing queue
- **WHEN** `ListReviewItems` fails with an unavailable error and `ListModerationQueue` succeeds
- **THEN** the listing rows render, no assistant rows appear, and the shared error state says that the assistant replies were not read and offers "Thử lại"
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `keeps listings when review items fail`

#### Scenario: Moderation UI: Unread replies do not make an empty queue
- **WHEN** `ListReviewItems` fails and the queue page has no listing rows, on the first page or on a page of replies only
- **THEN** the shared error state with "Thử lại" is shown and the page does not say that the queue is empty
- **VERIFIED BY**: `apps/admin/src/app/admin/listings/page.test.tsx` `does not call the queue empty when the answers were not read`; `apps/admin/src/app/admin/listings/page.test.tsx` `offers a retry on a later page of answers only`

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
