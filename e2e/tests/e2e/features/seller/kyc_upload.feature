@seller @seller_kyc_ui
Feature: Seller verification page and ID document upload
  The seller app serves /seller/verification: the signed-in seller's own KYC status in Vietnamese and,
  when no submission is pending or verified, an upload form that sends each file to a presigned URL
  and then submits the documents. Statuses are reached only through the real KYC RPCs (SubmitKyc and
  an admin ReviewKyc); faults are real service stops, never intercepted routes.
  (seller-kyc-ui)

  # ── Upload ─────────────────────────────────────────────────────────────
  @needsSeller
  Scenario: Three valid files are uploaded and submitted
    Given a seeded seller is logged in
    And the seller has no KYC submission
    And another seller was approved by an admin through ReviewKyc
    When the seller opens the verification page
    Then the verification page shows "Chưa gửi hồ sơ" and the upload form
    And the verification page shows only the signed-in seller's own status
    When the seller chooses the document type "Giấy phép kinh doanh", selects 3 valid files, ticks the consent checkbox and presses "Gửi hồ sơ xác minh"
    Then the browser sent 3 uploads with the matching Content-Type and Content-Length
    And the seller's KYC submission holds 3 documents
    And the verification page shows "Đang chờ duyệt" and renders 0 file inputs
