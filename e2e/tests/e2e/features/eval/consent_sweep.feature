@eval @overlay_eval_labeling @needs_langfuse @eval_covert @eval_analytics
Feature: Consent withdrawal deletes covert labels

  Scenario: ER-27 A withdrawn consent deletes the user's covert labels (Withdrawn consent deletes covert labels)
    Given a consenting buyer "buyer-1" with 3 snapshotted replies
    And a consenting buyer "buyer-2" with 1 snapshotted reply
    And "buyer-1" has sent a thumb for reply 1
    And the export holds a card click on reply 2 and a card click on reply 3 of "buyer-1"
    And the export holds a card click on reply 1 of "buyer-2"
    And within 150 seconds 3 behaviour labels and 1 buyer thumb are stored
    When "buyer-1" withdraws analytics consent
    Then within 150 seconds no covert label of "buyer-1" remains
    And the covert labels of "buyer-2" remain
