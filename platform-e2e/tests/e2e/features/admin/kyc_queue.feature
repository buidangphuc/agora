@admin @kyc_queue
Feature: Admin KYC verification queue in the browser (admin-kyc-queue)
  /admin/cases?tab=kyc lists seller KYC submissions oldest first, opens documents only through the
  audited RPC and lets an admin approve or reject. Scenario names echo the spec scenarios of
  openspec/changes/archive/2026-11-17-admin-kyc-queue (capability admin-kyc-queue-ui). Submissions are created through
  the real RPCs (CreateKycUploadUrl, presigned PUT, SubmitKyc). Scenarios that need an exact queue
  first clear the PENDING queue through ReviewKyc. Every refusal is paired with a positive control.

  @destructive
  Scenario: KYC queue: Pending submissions are listed oldest first
    Given the PENDING KYC queue is empty
    And sellers "A", "B" and "C" each submit KYC one after another
    And the seeded admin is signed in the browser
    When the visitor opens the KYC tab
    Then the table shows 3 rows in the order of sellers "A", "B", "C"
    And each row shows the seller user id, its document count and its creation time in UTC+07:00

  Scenario: KYC queue: Viewing a document reveals a 5-minute link and writes the audit entry
    Given seller "A" has a pending KYC submission with 2 documents
    And the seeded admin is signed in the browser
    When the visitor opens the KYC tab
    And the admin clicks "Xem tài liệu 1" on the row of seller "A"
    Then the row of seller "A" shows a "Mở tài liệu" link that opens in a new tab with rel "noopener noreferrer"
    And the link expires at most 5 minutes after the click
    And team-audit holds 1 kyc.document_view events for the submission of seller "A" by the seeded admin
    When the admin clicks "Xem tài liệu 1" on the row of seller "A"
    And the admin clicks "Xem tài liệu 2" on the row of seller "A"
    Then team-audit holds 3 kyc.document_view events for the submission of seller "A" by the seeded admin

  Scenario: KYC queue: Approve removes the row and verifies the seller
    Given seller "A" has a pending KYC submission
    And the seeded admin is signed in the browser
    When the visitor opens "/admin/cases?tab=reports"
    Then the tab strip shows "Báo cáo", "Hàng chờ duyệt" and "Xác minh người bán"
    And the tab "Xác minh người bán" links to "/admin/cases?tab=kyc"
    When the visitor opens the KYC tab
    And the admin clicks "Duyệt" on the row of seller "A"
    Then the toast "Đã duyệt hồ sơ xác minh." is shown
    And the submission of seller "A" is no longer listed as pending
    And the verification status of seller "A" is "VERIFICATION_STATUS_VERIFIED"

  Scenario: KYC queue: Reject with a reason code
    Given seller "A" has a pending KYC submission
    And the seeded admin is signed in the browser
    When the visitor opens the KYC tab
    And the admin clicks "Từ chối" on the row of seller "A"
    And the admin picks the reason "Giấy tờ không đọc được" and confirms
    Then the toast "Đã từ chối hồ sơ xác minh." is shown
    And the submission of seller "A" is no longer listed as pending
    And the gateway lists the submission of seller "A" as rejected with reason code "document_unreadable"
    When the visitor opens the KYC tab with status "REJECTED"
    Then the row of seller "A" shows "Đã từ chối" and "document_unreadable"
