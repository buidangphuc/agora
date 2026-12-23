@eval @overlay_eval_labeling @needs_langfuse @eval_covert
Feature: Buyer thumbs are stored only with consent

  Scenario: ER-09 A consenting buyer's thumb is stored (Consenting buyer thumb is stored)
    Given a buyer "buyer-2" without analytics consent and 1 snapshotted reply
    When "buyer-2" sends helpful=true for reply 1
    Then the call succeeds
    And the response says stored false
    And no label exists for reply 1
    Given a buyer "buyer-1" with analytics consent and 1 snapshotted reply
    When "buyer-1" sends helpful=false for reply 1
    Then the call succeeds
    And the response says stored true
    And exactly one FAIL label with source buyer_thumb exists for reply 1
