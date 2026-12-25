Feature: KYC reviews are audited
  ReviewKyc writes one audit event (kyc.review) before the decision is applied and fails
  closed when audit is unavailable. Scenario names echo the spec scenarios of
  openspec/changes/archive/2026-10-18-verification-kyc-audit. Events are read back through QueryAuditLog as admin.

  Scenario: A refused KYC review writes no audit event (Non-admin approval writes no event end to end)
    Given a signed-in buyer with a pending KYC submission
    When the buyer approves their own KYC submission
    Then the verification gateway call returns 403
    And no audit event exists for the submission
