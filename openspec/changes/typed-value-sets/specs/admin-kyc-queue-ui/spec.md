## MODIFIED Requirements

### Requirement: Admins approve or reject pending submissions

"Duyệt" and "Từ chối" SHALL appear only on `PENDING` rows. Approve SHALL call `ReviewKyc(id, "approve")` with no
`reject_reason`. Reject SHALL open a dialog requiring one named value of `KycRejectReason`, each with its Vietnamese label, and SHALL call
`ReviewKyc(id, "reject", reject_reason)`; confirming without a reason SHALL NOT call the RPC. The server action SHALL validate
the decision and reason against the fixed values before calling the gateway. After success the page SHALL refresh and the
row SHALL leave the `PENDING` list.

#### Scenario: KYC queue: Approve removes the row and verifies the seller
- **WHEN** an admin clicks "Duyệt" on a pending submission
- **THEN** a success toast "Đã duyệt hồ sơ xác minh." shows, the row is gone from the pending list, and `GetVerificationStatus` for that seller returns `VERIFIED`
- **VERIFIED BY**: e2e/tests/e2e/features/admin/kyc_queue.feature: KYC queue: Approve removes the row and verifies the seller

#### Scenario: KYC queue: Reject with a reason code
- **WHEN** an admin clicks "Từ chối", picks "Giấy tờ không đọc được" and confirms
- **THEN** `ReviewKyc` is called with decision `reject` and `reject_reason` `DOCUMENT_UNREADABLE`, a toast "Đã từ chối hồ sơ xác minh." shows, and the `REJECTED` filter lists the row with "Giấy tờ không đọc được"
- **VERIFIED BY**: e2e/tests/e2e/features/admin/kyc_queue.feature: KYC queue: Reject with a reason code

#### Scenario: KYC queue: Reject without a reason is blocked
- **WHEN** an admin confirms the reject dialog without choosing a reason
- **THEN** the dialog shows "Vui lòng chọn lý do." and `ReviewKyc` is called 0 times
- **VERIFIED BY**: e2e/tests/e2e/features/admin/kyc_queue.feature: KYC queue: Reject without a reason is blocked

#### Scenario: KYC queue: Forged decision or reason is refused by the action
- **WHEN** the review server action is invoked with decision `ban` or with reason code `Bad Reason!`
- **THEN** the action returns "Dữ liệu không hợp lệ; hồ sơ không thay đổi." and `ReviewKyc` is called 0 times
- **VERIFIED BY**: apps/admin/src/features/admin/kycActions.test.ts `KYC queue: Forged decision or reason is refused by the action - reviewKycAction refuses a forged decision or reason code (%s)`

#### Scenario: KYC queue: Reviewing your own submission is refused
- **WHEN** an admin who is also the submitting user clicks "Duyệt" on their own submission and the service answers `PERMISSION_DENIED`
- **THEN** an error toast "Bạn không thể xử lý hồ sơ của chính mình hoặc không có quyền thực hiện thao tác này." shows and the row stays `PENDING`
- **VERIFIED BY**: e2e/tests/e2e/features/admin/kyc_queue.feature: KYC queue: Reviewing your own submission is refused

#### Scenario: KYC queue: A non-admin cannot review
- **WHEN** a session without the `admin` scope invokes the review server action
- **THEN** the action returns "Bạn không có quyền thực hiện thao tác này." and `ReviewKyc` is called 0 times
- **VERIFIED BY**: apps/admin/src/features/admin/kycActions.test.ts `KYC queue: A non-admin cannot review - reviewKycAction refuses a non-admin`

#### Scenario: KYC queue: Second decision on the same submission fails
- **WHEN** two admins both click "Duyệt" on the same submission and the second `ReviewKyc` answers `FAILED_PRECONDITION`
- **THEN** the second admin sees "Hồ sơ đã được xử lý hoặc không còn ở trạng thái chờ." and the row disappears from their pending list after refresh
- **VERIFIED BY**: e2e/tests/e2e/features/admin/kyc_queue.feature: KYC queue: Second decision on the same submission fails

#### Scenario: KYC queue: Review failure leaves the row unchanged
- **WHEN** `ReviewKyc` times out or answers `UNAVAILABLE` (for example the audit write failed)
- **THEN** an error toast "Không xử lý được hồ sơ. Vui lòng thử lại sau." shows and the row stays `PENDING`
- **VERIFIED BY**: e2e/tests/e2e/features/admin/kyc_queue.feature: KYC queue: Review failure leaves the row unchanged
