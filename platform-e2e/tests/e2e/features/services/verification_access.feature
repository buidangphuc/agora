Feature: KYC review is an admin-only action
  ReviewKyc is enforced in team-verification from the gateway-forwarded principal:
  it needs the admin scope and a reviewer can never review their own submission.
  The gateway stays a plain forwarder.

  Scenario: An admin approves a seller's KYC
    Given a seller with a pending KYC submission
    Then the seller's verification status is still not verified
    Given an admin is logged in
    When the admin approves the seller's KYC submission
    Then the verification gateway call returns 200
    And the seller's verification status is verified
    And exactly one kyc.review audit event exists for the submission with decision "approve"
