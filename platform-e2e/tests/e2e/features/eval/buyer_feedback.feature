@eval @eval_covert
Feature: Buyer thumbs are stored only with consent

  Scenario: ER-09 A consenting buyer's thumb is stored (Consenting buyer thumb is stored)
    Given a buyer "buyer-1" with analytics consent and 1 snapshotted reply
    When "buyer-1" sends helpful=false for reply 1
    Then the call succeeds
    And the response says stored true
    And exactly one FAIL label with source buyer_thumb exists for reply 1

  Scenario: ER-10 Without consent nothing is stored (No consent no label)
    Given a buyer "buyer-1" without analytics consent and 1 snapshotted reply
    When "buyer-1" sends helpful=true for reply 1
    Then the call succeeds
    And the response says stored false
    And no label exists for reply 1

  @destructive
  Scenario: ER-11 Identity unavailable fails closed (Consent outage fails closed)
    Given a buyer "buyer-1" with analytics consent and 1 snapshotted reply
    And the identity service is stopped
    When "buyer-1" sends helpful=true for reply 1
    Then the call fails with UNAVAILABLE
    And no label exists for reply 1

  Scenario: ER-12 A buyer cannot rate another buyer's reply (Cannot rate another buyer's reply)
    Given a buyer "buyer-1" with analytics consent and 1 snapshotted reply
    And a buyer "buyer-2" with analytics consent and 1 snapshotted reply
    When "buyer-1" sends helpful=true for reply 1 of "buyer-2"
    Then the call fails with NOT_FOUND
    When "buyer-1" sends helpful=true for an unknown request id
    Then the call fails with NOT_FOUND
    And both NOT_FOUND messages are identical
    And no label exists for reply 1

  Scenario: ER-34 A reply not yet snapshotted is not found (Unsnapshotted reply is not found yet)
    Given a buyer "buyer-1" with analytics consent and an unsnapshotted reply
    When "buyer-1" sends helpful=true for reply 1
    Then the call fails with NOT_FOUND
    When the reply of "buyer-1" has been snapshotted
    And "buyer-1" sends helpful=true for reply 1
    Then the call succeeds
    And the response says stored true

  Scenario: ER-13 A repeat thumb replaces the earlier one (Repeat thumb replaces the earlier one)
    Given a buyer "buyer-1" with analytics consent and 1 snapshotted reply
    When "buyer-1" sends helpful=true for reply 1
    And "buyer-1" sends helpful=false for reply 1
    Then exactly one FAIL label with source buyer_thumb exists for reply 1

  Scenario: ER-14 Unauthenticated or unscoped calls are denied (Thumb needs ai:use)
    Given a buyer "buyer-1" with analytics consent and 1 snapshotted reply
    When "nobody" sends helpful=true for reply 1 of "buyer-1"
    Then the call fails with UNAUTHENTICATED
    When "noscope-1" sends helpful=true for reply 1 of "buyer-1"
    Then the call fails with PERMISSION_DENIED
    And no label exists for reply 1

  Scenario: ER-15 Request id length is bounded (Request id length is bounded)
    Given a buyer "buyer-1" with analytics consent and 1 snapshotted reply with a 128 character request id
    When "buyer-1" sends helpful=true for an empty request id
    Then the call fails with INVALID_ARGUMENT
    When "buyer-1" sends helpful=true for a request id of 129 characters
    Then the call fails with INVALID_ARGUMENT
    When "buyer-1" sends helpful=true for reply 1
    Then the call succeeds
    And the response says stored true
