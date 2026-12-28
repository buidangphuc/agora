@shop @auth
Feature: Shop service
  A shop is a thing of its own, with an owner, a status and a place it sends from (change
  shop-service). Every account, shop and staff group is made by the scenario.

  Scenario: Shop: From the owner to the staff
    Given a seller opens a shop
    And a staff member who may view and suspend shops
    When the member suspends the shop
    And the seller closes and reopens the shop
    Then a visitor reads the shop as suspended
    When the member lifts the suspension
    Then a visitor reads the shop as active
    And the audit log has both suspension changes of the member

  Scenario: Shop: A visitor reads it without the ward
    Given a seller opens a shop
    When a visitor reads the shop by id, by slug and by owner
    Then the three answers show the same shop without the ward and the reason
