Feature: KYC documents are uploaded, reviewed, listed and erased through private storage
  Scenario titles are the spec scenarios of openspec/changes/archive/2026-11-17-verification-kyc-documents
  (capability kyc-documents). Sellers upload to presigned URLs for the private kyc-documents bucket,
  SubmitKyc accepts only keys issued to the caller, admins review through an oldest-first queue and an
  audited document link, and retention and UserErased remove the stored files.

  Scenario: Verified seller shows a badge
    Given seller "V" has a verified KYC submission
    And seller "P" has a pending KYC submission
    And seller "R" has a rejected KYC submission with reason_code "document_unreadable"
    When an anonymous caller asks for the public badges of sellers "V", "P", "R" and an unknown id
    Then the call succeeds
    And 4 badge entries are returned with verified true only for seller "V"
    And seller "R" reads verification status "VERIFICATION_STATUS_REJECTED"
    And the reject_reason_code is "document_unreadable"

  Scenario: A document replaced after the submission cannot be approved
    Given seller "A" has a pending KYC submission
    When seller "A" uploads another file of the same type and size through the first upload URL
    Then the admin cannot open or approve the submission of seller "A" because "DOCUMENT_CHANGED"
    And the admin can still reject the submission of seller "A" with reason_code "document_mismatch"

  @slow
  Scenario: UserErased removes the user's KYC data
    Given seller "A" has a verified KYC submission
    And seller "A" has a rejected second KYC submission with reason_code "document_expired"
    And seller "B" has a verified KYC submission
    When UserErased for seller "A" is published on identity.events
    Then within the erasure window no object exists under the key prefix of seller "A"
    And the admin queue holds no submission of seller "A"
    And the admin reads the verification status of seller "A" as "VERIFICATION_STATUS_NOT_SUBMITTED"
    And seller "B" still has 1 submissions and all objects of the submission of seller "B" exist
