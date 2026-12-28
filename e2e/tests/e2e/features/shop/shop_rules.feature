@shop @auth
Feature: A shop that is not active does not sell
  Closing or suspending a shop takes its products off sale until it is active again (change
  shop-rules). Every account, shop, product and staff group is made by the scenario.

  Scenario: Shop rules: Close, buy and reopen
    Given a selling shop whose product is findable
    And a second selling shop whose product is findable
    When the owner of the first shop closes it
    Then the product of the first shop leaves the search and is held for its shop
    And the owner cannot put another product on sale
    And the owner can still buy the product of the second shop
    When the owner of the first shop reopens it
    Then the product of the first shop is findable again

  Scenario: Shop rules: The shop team suspends a shop
    Given a selling shop whose product is findable
    And a member of a group who may view and suspend shops
    And a member of a group who may view vouchers only
    When the shop member suspends the shop on the screen of the staff app
    Then the product of the first shop leaves the search and is held for its shop
    And the voucher member is refused on the shop page and by the gateway
    When the shop member lifts the suspension on the screen of the staff app
    Then the product of the first shop is findable again
