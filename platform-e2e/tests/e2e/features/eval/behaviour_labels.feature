@eval @eval_covert @eval_analytics
Feature: Behaviour labels and A/B aggregates come from the analytics Parquet export

  Scenario: ER-16 Behaviour yields weak labels (Behaviour yields weak labels)
    Given a consenting buyer "buyer-1" with 4 snapshotted replies where reply 4 repeats the question of reply 3
    And the export holds a card click on reply 1 and an add-to-cart on reply 2 and an impression on reply 3 of "buyer-1"
    Then within 150 seconds the behaviour labels of "buyer-1" are PASS for reply 1, PASS for reply 2 and FAIL for reply 3
    And exactly 3 behaviour labels exist

  Scenario: ER-17 Rows without consent are dropped (Unconsented rows are dropped)
    Given a buyer "buyer-1" without analytics consent and 1 snapshotted reply
    And the no_consent dropped-rows counter is noted
    And the export holds a card click on reply 1 of "buyer-1"
    Then within 150 seconds the no_consent dropped-rows counter has increased by 1
    And exactly 0 behaviour labels exist

  Scenario: ER-19 Arm aggregates are computed (Arm aggregates are computed)
    Given consenting buyers "buyer-1" and "buyer-2" own 100 replies in arm "A" and 100 replies in arm "B"
    And the export holds for arm "A" 100 impressions, 20 card clicks and 10 add-to-carts
    And the export holds for arm "B" 100 impressions, 30 card clicks and 15 add-to-carts
    Then within 180 seconds the arm view shows arm "A" with card_click_rate 0.2 and add_to_cart_rate 0.1
    And the arm view shows arm "B" with card_click_rate 0.3 and add_to_cart_rate 0.15
