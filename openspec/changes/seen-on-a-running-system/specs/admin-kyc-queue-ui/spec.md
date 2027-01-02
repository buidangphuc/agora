## MODIFIED Requirements

### Requirement: The queue shows that a document changed after the submission

When opening a document or approving a submission is refused with reason `DOCUMENT_CHANGED`, the row SHALL show the alert
"Tài liệu đã thay đổi hoặc bị xóa sau khi gửi." next to its documents and SHALL no longer show the button "Duyệt". On a pending
row the alert SHALL also say that the submission can only be rejected, and "Từ chối" SHALL stay. Other rows SHALL NOT change.

#### Scenario: KYC queue: A replaced document leaves only the rejection
- **WHEN** the gateway answers `FAILED_PRECONDITION` with reason `DOCUMENT_CHANGED` to "Xem tài liệu 1" or to "Duyệt" on a pending row
- **THEN** that row shows one alert, no "Mở tài liệu" link and no "Duyệt" button, "Từ chối" opens the reject dialog, and the other rows keep "Duyệt"
- **VERIFIED BY**: `apps/admin/src/features/admin/KycQueueView.test.tsx` `KYC queue: A replaced document leaves only the rejection`; `apps/admin/src/features/admin/kycActions.test.ts` `KYC queue: A replaced document leaves only the rejection`; `apps/admin/src/lib/gateway/kyc.contract.test.ts` `KYC queue: A replaced document leaves only the rejection`
