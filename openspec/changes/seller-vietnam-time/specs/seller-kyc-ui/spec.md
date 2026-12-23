## MODIFIED Requirements

### Requirement: Seller sees their verification status

The seller app SHALL provide `/seller/verification` showing the signed-in seller's own status from `GetVerificationStatus`, in Vietnamese,
with a text label for each of `NOT_SUBMITTED`, `PENDING`, `VERIFIED` and `REJECTED`, and the reject reason for `REJECTED`.
`document_type_invalid` SHALL have its own text. `suspected_fraud` and `other` SHALL show the generic text and SHALL NOT be named to the seller.

#### Scenario: A seller who never submitted sees NOT_SUBMITTED and the form
- **WHEN** a seller with no submission opens `/seller/verification`
- **THEN** the page shows the label "Chưa gửi hồ sơ" and the upload form, and 0 requests use a user id other than the caller's
- **VERIFIED BY**: `e2e/tests/e2e/features/seller/kyc_upload.feature` `Three valid files are uploaded and submitted`

#### Scenario: A pending submission hides the form
- **WHEN** a seller whose latest submission is `PENDING` opens the page
- **THEN** the page shows "Đang chờ duyệt" and renders 0 file inputs
- **VERIFIED BY**: `apps/seller/src/app/seller/verification/page.test.tsx` `A pending submission hides the form`

#### Scenario: A verified seller sees the verified state
- **WHEN** a seller whose latest submission is `VERIFIED` opens the page
- **THEN** the page shows "Đã xác minh" and renders 0 file inputs
- **VERIFIED BY**: `apps/seller/src/features/seller/verification/VerificationPanel.test.tsx` `A verified seller sees the verified state`

#### Scenario: A rejected submission shows the reason and allows resubmission
- **WHEN** a seller whose latest submission is `REJECTED` with `reject_reason_code` `document_unreadable` opens the page
- **THEN** the page shows "Bị từ chối" with the Vietnamese text for that code and renders the upload form again
- **VERIFIED BY**: `apps/seller/src/features/seller/verification/VerificationPanel.test.tsx` `A rejected submission shows the reason and allows resubmission`, `apps/seller/src/features/seller/verification/VerificationPanel.test.tsx` `A rejected submission shows the reason and allows resubmission`

#### Scenario: An unknown reject reason code falls back to a generic text
- **WHEN** the status response carries a `reject_reason_code` the UI has no text for
- **THEN** the page shows the generic text "Hồ sơ chưa đạt yêu cầu, vui lòng gửi lại" and never renders the raw code
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/verificationStatus.test.ts` `falls back to the generic text for an unknown reject reason code`

#### Scenario: Status read failure is shown as an error, not as not-submitted
- **WHEN** `GetVerificationStatus` fails with `UNAVAILABLE`
- **THEN** the page shows an error Alert with a "Thử lại" link and renders 0 upload forms
- **VERIFIED BY**: `apps/seller/src/app/seller/verification/page.test.tsx` `Status read failure is shown as an error, not as not-submitted`

#### Scenario: A guest is sent to login
- **WHEN** an anonymous visitor opens `/seller/verification`
- **THEN** the response redirects to the login page with the return path `/seller/verification`
- **VERIFIED BY**: `apps/seller/src/app/seller/verification/page.test.tsx` `A guest is sent to login`

#### Scenario: A buyer without seller scope cannot use the page
- **WHEN** a signed-in user without the `listing.write` scope opens `/seller/verification`
- **THEN** the seller onboarding screen ("Đồng ý và trở thành Người Bán") renders instead of the page and 0 verification calls are made
- **VERIFIED BY**: `apps/seller/src/app/seller/layout.test.tsx` `[Users UI: Seller layout shows the seller-account notice to a buyer] shows onboarding in place for a buyer`

#### Scenario: A wrong document type is named and suspected fraud is not
- **WHEN** the latest submission is `REJECTED` with `document_type_invalid`, then with `suspected_fraud`, then with `other`
- **THEN** the first shows "Loại giấy tờ không hợp lệ, vui lòng gửi đúng loại giấy tờ được yêu cầu" and the other two show "Hồ sơ chưa đạt yêu cầu, vui lòng gửi lại"
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/verificationStatus.test.ts` `names a wrong document type and keeps suspected fraud generic`
