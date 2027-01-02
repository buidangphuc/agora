# admin-kyc-queue-ui Specification

## Purpose
Lets an admin work the queue of KYC submissions in the cockpit: list them oldest first, open the documents through the audited RPC, and approve or reject the pending ones.

## Requirements

### Requirement: The queue lists submissions oldest first with a status filter and paging

`/admin/kyc` SHALL call `ListKycSubmissions` with the status from the `status` query parameter (`PENDING` default; `VERIFIED` and
`REJECTED` accepted case-insensitively; any other value falls back to `PENDING`), page size 20 and the `cursor` parameter
(trimmed, at most 256 characters), and SHALL render the rows in the order returned (oldest first). Each row SHALL show the
submission id, user id, document type, document count, submitted time formatted `YYYY-MM-DD HH:mm:ss` in UTC+07:00, status
text and reason code. A "Trang sau" link carrying the next cursor SHALL appear only when the response has a next cursor.

#### Scenario: KYC queue: Pending submissions are listed oldest first
- **WHEN** a member with `kyc.view` opens `/admin/kyc` while 3 submissions are `PENDING`, created at t1 < t2 < t3
- **THEN** the table shows 3 rows in the order t1, t2, t3, each with its user id, document count and time in UTC+07:00
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestListKycSubmissionsPendingQueuePagedOldestFirst`; `contexts/identity/verification/internal/store/kyc_list_paging_test.go` `TestPendingQueueIsPagedOldestFirstWithoutGaps`; `apps/admin/src/features/admin/KycQueueView.test.tsx` `renders rows in the given order with user id, count and UTC+07:00 time (KYC queue: Pending submissions are listed oldest first)`; `apps/admin/src/lib/gateway/kyc.contract.test.ts` `listKycSubmissions reads a generated response`

#### Scenario: KYC queue: Page boundary at 20 rows
- **WHEN** 21 submissions are `PENDING` and the member opens the tab
- **THEN** the table shows 20 rows and a "Trang sau" link, and following it shows the 21st row and no "Trang sau" link
- **VERIFIED BY**: `apps/admin/src/features/admin/KycQueueView.test.tsx` `shows a Trang sau link with the cursor only when there is a next page (KYC queue: Page boundary at 20 rows)`; `contexts/identity/verification/internal/store/kyc_list_paging_test.go` `TestPendingQueueDefaultPageEndsAtTwentyRows`

#### Scenario: KYC queue: Unknown status or oversized cursor falls back
- **WHEN** a member with `kyc.view` opens `/admin/kyc?status=bogus&cursor=` followed by 300 characters
- **THEN** the page does not error, calls `ListKycSubmissions` with status `PENDING` and a cursor of exactly 256 characters
- **VERIFIED BY**: `apps/admin/src/features/admin/domain/kycParams.test.ts` `kyc status falls back to PENDING and cursor is capped at 256 (KYC queue: Unknown status or oversized cursor falls back)`

#### Scenario: KYC queue: Empty queue
- **WHEN** no submission is `PENDING` and a member with `kyc.view` opens the tab
- **THEN** the page shows the empty message "Không có hồ sơ nào đang chờ duyệt." and no table rows
- **VERIFIED BY**: `apps/admin/src/features/admin/KycQueueView.test.tsx` `shows the empty message and no rows (KYC queue: Empty queue)`

#### Scenario: KYC queue: Decided submissions are reachable through the filter
- **WHEN** a member with `kyc.view` opens `/admin/kyc?status=REJECTED` while one submission was rejected with reason code `document_unreadable`
- **THEN** the row shows status "Bị từ chối", the reason code and no "Duyệt" or "Từ chối" buttons
- **VERIFIED BY**: `apps/admin/src/features/admin/KycQueueView.test.tsx` `shows decided rows with status, reason code and no action buttons (KYC queue: Decided submissions are reachable through the filter)`; `apps/admin/src/app/admin/kyc/page.test.tsx` `kyc page: forwards status and cursor (KYC queue: Decided submissions are reachable through the filter)`

#### Scenario: KYC queue: List failure shows a retry message
- **WHEN** `ListKycSubmissions` fails with `UNAVAILABLE` or times out after 5 seconds
- **THEN** the tab strip stays visible and the page shows the alert "Không tải được danh sách hồ sơ xác minh. Vui lòng thử lại sau." with no upstream address or stack text
- **VERIFIED BY**: `apps/admin/src/app/admin/kyc/page.test.tsx` `kyc page: list failure shows the retry alert (KYC queue: List failure shows a retry message)`

### Requirement: Documents are opened only through the audited RPC

The buttons "Xem tài liệu N" SHALL be drawn only with `kyc.open_document`; without it the row shows the document count.
The view-document server action SHALL ask for `kyc.open_document` before a call. Clicking "Xem tài liệu N" on a row SHALL call `GetKycDocumentUrl` once with that `submission_id` and `index = N-1`
(0 to `document_count - 1`), and only after a successful response SHALL read the file from the link without the browser cache and show it on the page, a JPEG or PNG as a picture and a PDF in a frame, with a link "Mở tài liệu" with `target="_blank"` and
`rel="noopener noreferrer"` plus the expiry time. The page SHALL NOT contain any document URL before that click, SHALL NOT log
or store the URL, and SHALL NOT retry the call automatically. A file that cannot be read or drawn SHALL show "Không mở được tài liệu." with "Thử lại", a new audited call, and SHALL NOT count as shown. When the link expires the document and the link SHALL leave the page. Buttons SHALL exist only for indices below `document_count`.

#### Scenario: KYC queue: Viewing a document reveals a 5-minute link and writes the audit entry
- **WHEN** a member with `kyc.open_document` clicks "Xem tài liệu 1" on a pending submission with 2 documents
- **THEN** one `kyc.document_view` audit entry exists with the member as actor and that submission id, and the row shows a "Mở tài liệu" link whose expiry is at most 5 minutes after the click
- **VERIFIED BY**: e2e/tests/e2e/features/admin/kyc_queue.feature: KYC queue: Viewing a document reveals a 5-minute link and writes the audit entry

#### Scenario: KYC queue: A document that cannot be shown does not count
- **WHEN** the object store refuses, cannot be reached, answers with something else than a picture or a PDF, or the picture cannot be drawn
- **THEN** the row says that the document was not opened, offers a retry, and "Duyệt" stays disabled
- **VERIFIED BY**: `apps/admin/src/features/admin/KycQueueView.test.tsx` `keeps approval closed when the picture cannot be drawn, and offers a retry`; `apps/admin/src/features/admin/KycQueueView.test.tsx` `draws nothing when the store %s`

#### Scenario: KYC queue: An expired document leaves the page
- **WHEN** the link of a shown document expires
- **THEN** the document and its link are removed and the page says to open it again
- **VERIFIED BY**: `apps/admin/src/features/admin/KycQueueView.test.tsx` `takes the document off the page when its link expires`; `contexts/identity/verification/internal/objects/presign_test.go` `TestPresignedGetForbidsStoringTheFile`

#### Scenario: KYC queue: Each view is a separate audited call
- **WHEN** a member with `kyc.open_document` clicks "Xem tài liệu 1" twice and "Xem tài liệu 2" once for the same submission
- **THEN** the audit log holds 3 `kyc.document_view` entries for that submission
- **VERIFIED BY**: e2e/tests/e2e/features/admin/kyc_queue.feature: KYC queue: Viewing a document reveals a 5-minute link and writes the audit entry

#### Scenario: KYC queue: No document URL is present before the click
- **WHEN** a member with `kyc.open_document` opens the tab and no "Xem tài liệu" button was clicked
- **THEN** the rendered page contains 0 presigned URLs and `GetKycDocumentUrl` is called 0 times
- **VERIFIED BY**: `apps/admin/src/features/admin/KycQueueView.test.tsx` `contains no link or URL before any click (KYC queue: No document URL is present before the click)`

#### Scenario: KYC queue: Audit store down fails closed
- **WHEN** a member with `kyc.open_document` clicks "Xem tài liệu 1" while the gateway answers `UNAVAILABLE` because the audit entry cannot be written
- **THEN** the row shows the alert "Không ghi được nhật ký truy cập nên chưa mở được tài liệu. Vui lòng thử lại sau." and no "Mở tài liệu" link exists
- **VERIFIED BY**: `apps/admin/src/features/admin/kycActions.test.ts` `KYC queue: Audit store down fails closed - unavailable gives the audit message and no url`

#### Scenario: KYC queue: Document button count matches the document count
- **WHEN** a submission has `document_count` 3
- **THEN** the row shows exactly 3 buttons "Xem tài liệu 1" to "Xem tài liệu 3" and no button for index 3
- **VERIFIED BY**: `apps/admin/src/features/admin/KycQueueView.test.tsx` `shows exactly documentCount view buttons (KYC queue: Document button count matches the document count)`

#### Scenario: KYC queue: A non-admin cannot obtain a document link
- **WHEN** a session without `kyc.open_document` invokes the view-document server action
- **THEN** the action returns the message "Bạn không có quyền thực hiện thao tác này." and `GetKycDocumentUrl` is called 0 times
- **VERIFIED BY**: apps/admin/src/features/admin/kycActions.test.ts `KYC queue: A non-admin cannot obtain a document link - viewKycDocumentAction refuses a non-admin`

#### Scenario: KYC queue: Unknown submission or index is refused
- **WHEN** the gateway answers `NOT_FOUND` or `INVALID_ARGUMENT` to `GetKycDocumentUrl`
- **THEN** the row shows "Không tìm thấy tài liệu này." and no link
- **VERIFIED BY**: apps/admin/src/features/admin/kycActions.test.ts `KYC queue: Unknown submission or index is refused - viewKycDocumentAction maps not_found and invalid to the not found message (%s)`

### Requirement: Admins approve or reject pending submissions

"Duyệt" and "Từ chối" SHALL appear only on `PENDING` rows and only with `kyc.decide`. The review server action SHALL ask for
`kyc.decide` before a call. For a member with `kyc.open_document`, "Duyệt" SHALL be disabled until every document of the row was shown on the page; a member without it decides on the work of a colleague who can open them, as `kyc-user-staff-access` says. "Duyệt" SHALL ask in the confirm dialog and SHALL
call `ReviewKyc(id, "approve")` with no `reject_reason`. Reject SHALL open a dialog requiring one named value of `KycRejectReason`, each with its Vietnamese label, and SHALL call
`ReviewKyc(id, "reject", reject_reason)`; confirming without a reason SHALL NOT call the RPC. The server action SHALL validate
the decision and reason against the fixed values before calling the gateway. After success the page SHALL refresh and the
row SHALL leave the `PENDING` list.

#### Scenario: KYC queue: Approve removes the row and verifies the seller
- **WHEN** a member with `kyc.decide` opens every document of a pending submission, clicks "Duyệt" and confirms
- **THEN** a success toast "Đã duyệt hồ sơ xác minh." shows, the row is gone from the pending list, and `GetVerificationStatus` for that seller returns `VERIFIED`
- **VERIFIED BY**: e2e/tests/e2e/features/admin/kyc_queue.feature: KYC queue: Approve removes the row and verifies the seller

#### Scenario: KYC queue: Reject with a reason code
- **WHEN** a member with `kyc.decide` clicks "Từ chối", picks "Giấy tờ không đọc được" and confirms
- **THEN** `ReviewKyc` is called with decision `reject` and `reject_reason` `DOCUMENT_UNREADABLE`, a toast "Đã từ chối hồ sơ xác minh." shows, and the `REJECTED` filter lists the row with "Giấy tờ không đọc được"
- **VERIFIED BY**: e2e/tests/e2e/features/admin/kyc_queue.feature: KYC queue: Reject with a reason code

#### Scenario: KYC queue: Reject without a reason is blocked
- **WHEN** a member with `kyc.decide` confirms the reject dialog without choosing a reason
- **THEN** the confirmation is disabled and `ReviewKyc` is called 0 times
- **VERIFIED BY**: `apps/admin/src/features/admin/KycRejectDialog.test.tsx` `blocks confirm without a reason (KYC queue: Reject without a reason is blocked)`

#### Scenario: KYC queue: Forged decision or reason is refused by the action
- **WHEN** the review server action is invoked with decision `ban` or with reason code `Bad Reason!`
- **THEN** the action returns "Dữ liệu không hợp lệ; hồ sơ không thay đổi." and `ReviewKyc` is called 0 times
- **VERIFIED BY**: apps/admin/src/features/admin/kycActions.test.ts `KYC queue: Forged decision or reason is refused by the action - reviewKycAction refuses a forged decision or reason code (%s)`

#### Scenario: KYC queue: Reviewing your own submission is refused
- **WHEN** a member with `kyc.decide` who is also the submitting user clicks "Duyệt" on their own submission and the service answers `PERMISSION_DENIED`
- **THEN** an error toast "Bạn không thể xử lý hồ sơ của chính mình hoặc không có quyền thực hiện thao tác này." shows and the row stays `PENDING`
- **VERIFIED BY**: `apps/admin/src/features/admin/kycActions.test.ts` `KYC queue: Reviewing your own submission is refused - forbidden from the service shows the self-review message and no refresh`; `contexts/identity/verification/internal/rpc/verification_test.go` `TestAdminCannotReviewOwnSubmission`

#### Scenario: KYC queue: A non-admin cannot review
- **WHEN** a session without `kyc.decide` invokes the review server action
- **THEN** the action returns "Bạn không có quyền thực hiện thao tác này." and `ReviewKyc` is called 0 times
- **VERIFIED BY**: apps/admin/src/features/admin/kycActions.test.ts `KYC queue: A non-admin cannot review - reviewKycAction refuses a non-admin`

#### Scenario: KYC queue: Second decision on the same submission fails
- **WHEN** two members both click "Duyệt" on the same submission and the second `ReviewKyc` answers `FAILED_PRECONDITION`
- **THEN** the second member sees "Hồ sơ đã được xử lý hoặc không còn ở trạng thái chờ." and the row disappears from their pending list after refresh
- **VERIFIED BY**: `apps/admin/src/features/admin/kycActions.test.ts` `KYC queue: Second decision on the same submission fails - failed_precondition shows the already-decided message`

#### Scenario: KYC queue: Review failure leaves the row unchanged
- **WHEN** `ReviewKyc` times out or answers `UNAVAILABLE` (for example the audit write failed)
- **THEN** an error toast "Không xử lý được hồ sơ. Vui lòng thử lại sau." shows and the row stays `PENDING`
- **VERIFIED BY**: `apps/admin/src/features/admin/KycRejectDialog.test.tsx` `keeps the dialog open and shows the error on failure (KYC queue: Review failure leaves the row unchanged)`

### Requirement: The queue shows that a document changed after the submission

When opening a document or approving a submission is refused with reason `DOCUMENT_CHANGED`, the row SHALL show the alert
"Tài liệu đã thay đổi hoặc bị xóa sau khi gửi." next to its documents and SHALL no longer show the button "Duyệt". On a pending
row the alert SHALL also say that the submission can only be rejected, and "Từ chối" SHALL stay. Other rows SHALL NOT change.

#### Scenario: KYC queue: A replaced document leaves only the rejection
- **WHEN** the gateway answers `FAILED_PRECONDITION` with reason `DOCUMENT_CHANGED` to "Xem tài liệu 1" or to "Duyệt" on a pending row
- **THEN** that row shows one alert, no "Mở tài liệu" link and no "Duyệt" button, "Từ chối" opens the reject dialog, and the other rows keep "Duyệt"
- **VERIFIED BY**: `apps/admin/src/features/admin/KycQueueView.test.tsx` `KYC queue: A replaced document leaves only the rejection`; `apps/admin/src/features/admin/kycActions.test.ts` `KYC queue: A replaced document leaves only the rejection`; `apps/admin/src/lib/gateway/kyc.contract.test.ts` `KYC queue: A replaced document leaves only the rejection`

### Requirement: The queue page opens with kyc.view

`/admin/kyc` SHALL redirect a request with no session principal or token to login through `redirectGuestToLogin`, SHALL
render "Không có quyền" when the principal lacks `kyc.view`, and SHALL NOT call the gateway in either case. When the gateway
answers `PermissionDenied` the page SHALL render the same refusal, and when it answers `Unauthenticated` it SHALL redirect to
login.

#### Scenario: KYC queue: Anonymous visitor is redirected to login
- **WHEN** a request with no session cookie opens `/admin/kyc`
- **THEN** the page redirects to `/login` with a return URL for the same page and `ListKycSubmissions` is called 0 times
- **VERIFIED BY**: `apps/admin/src/app/admin/kyc/page.test.tsx` `kyc page: anonymous visitor redirects and calls no RPC (KYC queue: Anonymous visitor is redirected to login)`

#### Scenario: KYC queue: Non-admin sees the 403 result
- **WHEN** a signed-in person without `kyc.view` opens `/admin/kyc`
- **THEN** the person is refused with "Không có quyền" and `ListKycSubmissions` is called 0 times
- **VERIFIED BY**: `apps/admin/src/app/admin/kyc/page.test.tsx` `kyc page: without kyc.view shows the 403 result and calls no RPC (KYC queue: Non-admin sees the 403 result)`

#### Scenario: KYC queue: Gateway refusal is shown as the same 403
- **WHEN** the principal carries `kyc.view` but the gateway answers `PermissionDenied` to `ListKycSubmissions`
- **THEN** the page renders "Không có quyền" and no table
- **VERIFIED BY**: `apps/admin/src/app/admin/kyc/page.test.tsx` `kyc page: gateway PermissionDenied renders the 403 result (KYC queue: Gateway refusal is shown as the same 403)`

#### Scenario: KYC queue: Expired session is sent to login
- **WHEN** the gateway answers `Unauthenticated` to `ListKycSubmissions` for a member with `kyc.view`
- **THEN** the page redirects to `/login`
- **VERIFIED BY**: `apps/admin/src/app/admin/kyc/page.test.tsx` `kyc page: Unauthenticated redirects to login (KYC queue: Expired session is sent to login)`

#### Scenario: KYC queue: The page stands alone
- **WHEN** a member with `kyc.view` alone opens the admin app
- **THEN** the menu has the page "Hồ sơ xác minh" at `/admin/kyc` and no other
- **VERIFIED BY**: `apps/admin/src/domain/areas.test.ts` `a verification member and a user member see their own page`

### Requirement: The documents of a submission stay clear of the action column

The queue SHALL put the column "Tài liệu" before "Gửi lúc" and "Trạng thái", so that on a screen too narrow for the table only an information column runs under the pinned column "Thao tác".

#### Scenario: KYC queue: The documents come before the time and the status
- **WHEN** a member opens the queue on a screen that is not wide enough for the table
- **THEN** the columns read "Mã hồ sơ", "Người bán", "Loại giấy tờ", "Tài liệu", "Gửi lúc", "Trạng thái", "Thao tác"
- **VERIFIED BY**: `apps/admin/src/features/admin/KycQueueView.test.tsx` `puts the documents before the time and the status`
