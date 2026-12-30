# seller-kyc-ui Specification

## Purpose
Lets a seller see their verification status and upload identity documents in the seller app.

## Requirements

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

### Requirement: Seller navigation and payout messaging point to verification

`SELLER_NAV` SHALL include "Xác minh danh tính" linking to `/seller/verification`, and the wallet page SHALL explain a blocked payout and link to
the verification page.

#### Scenario: Nav lists the verification page
- **WHEN** a seller opens any `/seller` page
- **THEN** the navigation contains exactly 1 entry "Xác minh danh tính" with href `/seller/verification`
- **VERIFIED BY**: `apps/seller/src/features/seller/SellerShell.test.tsx` `Nav lists the verification page: exactly one entry to /seller/verification`

#### Scenario: Wallet shows a notice while not verified
- **WHEN** a seller whose status is not `VERIFIED` opens `/seller/wallet`
- **THEN** the page shows the notice "Cần xác minh danh tính để rút tiền" with a link to `/seller/verification`
- **VERIFIED BY**: `apps/seller/src/app/seller/accounts.test.tsx` `Wallet shows a notice while not verified: %s`

#### Scenario: A refused payout shows the verification message
- **WHEN** a seller confirms a payout and the gateway returns `FAILED_PRECONDITION` "seller verification required"
- **THEN** the modal shows "Cần xác minh danh tính để rút tiền" with a link to `/seller/verification`, the balance is unchanged and the raw server text is not shown
- **VERIFIED BY**: `apps/seller/src/features/seller/PayoutButton.test.tsx` `A refused payout shows the verification message with a link`; `contexts/payment/payment/internal/upstream/verification_test.go` `TestPayoutGateRefusalCarriesItsReason`; `contexts/payment/payment/internal/rpc/payout_kyc_gate_test.go` `TestPayoutKycGate_SellerWhoLosesVerificationIsRefusedOnTheNextCall`; `apps/seller/src/features/seller/payout.contract.test.ts` `requestPayout refusal`

#### Scenario: Verification outage during payout shows a retry message
- **WHEN** the payout call fails with `UNAVAILABLE`
- **THEN** the modal shows "Chưa kiểm tra được trạng thái xác minh, vui lòng thử lại sau" and the confirm button is enabled again
- **VERIFIED BY**: `apps/seller/src/features/seller/actions.test.ts` `Verification outage during payout shows a retry message: UNAVAILABLE`

#### Scenario: A verified seller sees no notice and can pay out
- **WHEN** a `VERIFIED` seller with a balance above 0 opens `/seller/wallet` and confirms a payout
- **THEN** no verification notice is rendered and the payout succeeds with the toast "Đã tạo lệnh rút tiền"
- **VERIFIED BY**: `apps/seller/src/app/seller/accounts.test.tsx` `A verified seller sees no notice and can pay out`; `apps/seller/src/features/seller/PayoutButton.test.tsx` `A verified seller sees no notice and can pay out`; `contexts/payment/payment/internal/rpc/payout_kyc_gate_test.go` `TestPayoutKycGate_VerifiedSellerRequestsABankPayout`

### Requirement: KYC exists only in the seller app

`buyer` SHALL NOT serve `/account/verification` and SHALL NOT link to it.

#### Scenario: The buyer route is gone
- **WHEN** a signed-in buyer requests `/account/verification` on the buyer app
- **THEN** the response is 404
- **VERIFIED BY**: `apps/buyer/src/app/sellerRoutes.test.ts` `has no route in the buyer app`

#### Scenario: Buyer navigation has no verification link
- **WHEN** a signed-in buyer opens any `/account/*` page
- **THEN** the account nav and the top bar contain 0 links to `/account/verification`
- **VERIFIED BY**: `apps/buyer/src/components/shell/ConsumerShell.test.tsx` `[Buyer navigation has no verification link] the top bar has no link to /account/verification`

### Requirement: Shop page shows a public verified badge

`/shop/[id]` SHALL show a "Đã xác minh" badge if and only if `GetPublicBadges` returns `verified=true` for that seller, and SHALL expose no
other verification state.

#### Scenario: Verified seller's shop shows the badge
- **WHEN** anyone, including an anonymous visitor, opens the shop page of a `VERIFIED` seller
- **THEN** the page contains exactly 1 "Đã xác minh" badge
- **VERIFIED BY**: `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestGetPublicBadgesVerifiedSellerShowsBadge`; `apps/buyer/src/lib/gateway/verification.test.ts` `[Verified seller's shop shows the badge] maps verified=true to true`; `apps/buyer/src/app/(shop)/shop/[id]/page.test.tsx` `[Verified seller's shop shows the badge] renders exactly 1 Đã xác minh badge`

#### Scenario: Non-verified shops show no badge and no status
- **WHEN** anyone opens the shop page of a seller who is `PENDING`, `REJECTED` or `NOT_SUBMITTED`
- **THEN** the page contains 0 badges and none of the words "Đang chờ duyệt", "Bị từ chối" or "Chưa gửi hồ sơ"
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/shop/[id]/page.test.tsx` `[Non-verified shops show no badge and no status] renders no badge and no status words`, `contexts/identity/verification/internal/rpc/kyc_documents_test.go` `TestGetPublicBadgesVerifiedSellerShowsBadge`

#### Scenario: Badge lookup failure does not break the page
- **WHEN** `GetPublicBadges` fails or times out
- **THEN** the shop page still renders with HTTP 200 and 0 badges
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/shop/[id]/page.test.tsx` `[Badge lookup failure does not break the page] still renders the storefront with 0 badges`

#### Scenario: The badge call asks for the shop seller only
- **WHEN** the shop page is rendered
- **THEN** exactly 1 `GetPublicBadges` call is made with 1 user id equal to the shop's seller id
- **VERIFIED BY**: `apps/buyer/src/app/(shop)/shop/[id]/page.test.tsx` `[The badge call asks for the shop seller only] asks GetPublicBadges for the shop seller only`
