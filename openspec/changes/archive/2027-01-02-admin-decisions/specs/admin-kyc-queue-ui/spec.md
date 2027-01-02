## MODIFIED Requirements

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
