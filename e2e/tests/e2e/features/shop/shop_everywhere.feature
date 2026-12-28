@shop
Feature: A shop has one name and one address
  Screens and notices take the name of a shop from the shop service, never the personal name of the
  seller, and /shop/ leads to the address with the shop id (change shop-on-listings). Every account,
  shop and product is made by the scenario.

  Scenario: Shop name: The same everywhere
    Given a seller with a personal name, a shop and a published product
    And a signed-in buyer of that product
    When the seller renames the shop
    And the buyer opens a conversation and the seller sends a message
    Then the product page shows the new shop name and not the personal name
    And the shop page shows the new shop name and not the personal name
    And the chat shows the new shop name and not the personal name
    And the notice of the message names the new shop name and not the personal name

  Scenario: Shop address: An old share link
    Given a seller with a personal name, a shop and a published product
    When a visitor opens the shop page by the owner id sorted by rising price
    Then the address is the one with the shop id and keeps the sort
    And the page shows the name and the product of the shop
    When a visitor opens the shop page by the slug
    Then the address is the one with the shop id
    And the page shows the name and the product of the shop
