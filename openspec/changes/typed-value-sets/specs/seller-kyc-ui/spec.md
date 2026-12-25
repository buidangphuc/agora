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
- **WHEN** a seller whose latest submission is `REJECTED` with `reject_reason` `DOCUMENT_UNREADABLE` opens the page
- **THEN** the page shows "Bị từ chối" with the Vietnamese text for that code and renders the upload form again
- **VERIFIED BY**: `apps/seller/src/features/seller/verification/VerificationPanel.test.tsx` `A rejected submission shows the reason and allows resubmission`, `apps/seller/src/features/seller/verification/VerificationPanel.test.tsx` `A rejected submission shows the reason and allows resubmission`

#### Scenario: An unknown reject reason code falls back to a generic text
- **WHEN** the status response carries a `reject_reason` that this build does not know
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
- **WHEN** the latest submission is `REJECTED` with `DOCUMENT_TYPE_INVALID`, then with `SUSPECTED_FRAUD`, then with `OTHER`
- **THEN** the first shows "Loại giấy tờ không hợp lệ, vui lòng gửi đúng loại giấy tờ được yêu cầu" and the other two show "Hồ sơ chưa đạt yêu cầu, vui lòng gửi lại"
- **VERIFIED BY**: `apps/seller/src/features/seller/domain/verificationStatus.test.ts` `names a wrong document type and keeps suspected fraud generic`

### Requirement: Seller uploads ID documents through presigned URLs

The upload form SHALL accept 1 to 3 files of type image/jpeg, image/png or application/pdf, each 1 byte to 5 MiB, SHALL require a
document type (Căn cước công dân, Hộ chiếu or Giấy phép kinh doanh, none chosen at first) and the explicit consent checkbox, and SHALL upload each file by `CreateKycUploadUrl` followed by a browser `PUT` to the returned URL, then call
`SubmitKyc` with that `document_type`, the first `doc_ref` and the rest as `additional_doc_refs`.

#### Scenario: Three valid files are uploaded and submitted
- **WHEN** a seller selects 3 valid files, chooses a document type, ticks the consent checkbox and presses "Gửi hồ sơ xác minh"
- **THEN** 3 `CreateKycUploadUrl` calls, 3 `PUT` requests with matching `Content-Type` and `Content-Length`, and exactly 1 `SubmitKyc` call with 1 `doc_ref` and 2 `additional_doc_refs` occur, and the page then shows "Đang chờ duyệt"
- **VERIFIED BY**: e2e/tests/e2e/features/seller/kyc_upload.feature::Three valid files are uploaded and submitted

#### Scenario: Consent unticked blocks submission
- **WHEN** a seller selects a valid file but leaves the consent checkbox unticked
- **THEN** the submit button is disabled and 0 `CreateKycUploadUrl` calls are made
- **VERIFIED BY**: `apps/seller/src/features/seller/verification/KycUploadForm.test.tsx` `Consent unticked blocks submission`

#### Scenario: A file over 5 MiB is rejected before upload
- **WHEN** a seller selects a file of 5 MiB + 1 byte
- **THEN** the form shows "Tệp tối đa 5 MiB" for that file, the submit button is disabled and 0 network calls are made
- **VERIFIED BY**: `apps/seller/src/features/seller/verification/KycUploadForm.test.tsx` `A file over 5 MiB is rejected before upload`

#### Scenario: A file of exactly 5 MiB is accepted
- **WHEN** a seller selects a PNG of exactly 5 MiB (5242880 bytes)
- **THEN** the form shows no size error and submit is enabled once a document type is chosen and consent is ticked
- **VERIFIED BY**: `apps/seller/src/features/seller/verification/KycUploadForm.test.tsx` `A file of exactly 5 MiB is accepted`

#### Scenario: A wrong file type or an empty file is rejected
- **WHEN** a seller selects a `.gif` file or a 0-byte file
- **THEN** the form shows "Chỉ nhận JPG, PNG hoặc PDF" or "Tệp rỗng" respectively and submit is disabled
- **VERIFIED BY**: `apps/seller/src/features/seller/verification/KycUploadForm.test.tsx` `A wrong file type or an empty file is rejected`

#### Scenario: More than three files are refused
- **WHEN** a seller selects 4 files
- **THEN** the form keeps only the limit message "Tối đa 3 tệp", submit is disabled and 0 network calls are made
- **VERIFIED BY**: `apps/seller/src/features/seller/verification/KycUploadForm.test.tsx` `More than three files are refused`

#### Scenario: A failed PUT stops the submission
- **WHEN** the browser `PUT` of the second file fails or the presigned URL has expired
- **THEN** `SubmitKyc` is not called, the form shows "Tải tệp thất bại, vui lòng thử lại" and the seller can retry without re-selecting files
- **VERIFIED BY**: `apps/seller/src/features/seller/verification/KycUploadForm.test.tsx` `A failed PUT stops the submission and a retry reuses already uploaded refs`

#### Scenario: The server refuses a doc_ref
- **WHEN** `SubmitKyc` fails with `INVALID_ARGUMENT` or `PERMISSION_DENIED` because a doc_ref was not issued to the caller
- **THEN** the form shows "Hồ sơ không hợp lệ, vui lòng tải lại tệp" and the status stays unchanged
- **VERIFIED BY**: `apps/seller/src/features/seller/verification/actions.test.ts` `maps INVALID_ARGUMENT and PERMISSION_DENIED from SubmitKyc to the invalid documents message`

#### Scenario: Submit cannot be sent twice
- **WHEN** a seller double-clicks the submit button
- **THEN** exactly 1 `SubmitKyc` call is made
- **VERIFIED BY**: `apps/seller/src/features/seller/verification/KycUploadForm.test.tsx` `Submit cannot be sent twice`

#### Scenario: Image bytes and keys never reach logs or the server action payload
- **WHEN** an upload completes
- **THEN** the Server Action requests contain only content type, size, document type and `doc_ref` strings (0 file bytes), and the page DOM contains no presigned URL or `doc_ref`
- **VERIFIED BY**: `apps/seller/src/features/seller/verification/KycUploadForm.test.tsx` `Image bytes and keys never reach logs or the server action payload: actions get no File and the DOM shows no url or ref`
