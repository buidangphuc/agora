## MODIFIED Requirements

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
