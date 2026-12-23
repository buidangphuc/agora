@eval @overlay_eval_labeling @needs_langfuse @eval_covert @eval_analytics
Feature: Behaviour labels and A/B aggregates come from the analytics Parquet export

  Scenario: ER-16 Behaviour yields weak labels (Behaviour yields weak labels)
    Given a consenting buyer "buyer-1" with 4 snapshotted replies where reply 4 repeats the question of reply 3
    And the export holds a card click on reply 1 and an add-to-cart on reply 2 and an impression on reply 3 of "buyer-1"
    Then within 150 seconds the behaviour labels of "buyer-1" are PASS for reply 1, PASS for reply 2 and FAIL for reply 3
    And exactly 3 behaviour labels exist
