@admin @auth
Feature: Verification team
  A group of staff with kyc.view and kyc.decide decides on the documents of sellers and cannot open a
  file (change kyc-user-rights). Every account, group and submission is made by the scenario.

  Scenario: Verification team: Decides without opening a file
    Given a seller has sent a document for verification
    And a verification team member and a voucher team member created through the gateway
    When the verification member opens the queue of pending documents
    Then the row of the submission offers no file
    And the verification member's request for the file answers HTTP 403
    When the verification member approves the submission
    Then the seller is verified
    And the queue page says "Không có quyền" to the voucher member
