@shop @needsSeller
Feature: Shop display name
  As a buyer
  I want shops to show their real name instead of an id
  So that I can recognise a shop in its page and my cart

  Scenario: A cart with two sellers returns both names in one batch
    Given the seller sets the shop display name to "  Shop Alpha  "
    And a second seller sets the shop display name to "Shop Beta"
    And a buyer has one listing from each seller in the cart
    And the seller has a published listing
    When the cart sellers are resolved with a single batch lookup
    Then the batch lookup returns "Shop Alpha" and "Shop Beta" for the two cart sellers
    When the buyer opens the cart with the seeded session
    Then the cart shows two shop groups headed "Shop Alpha" and "Shop Beta"
    When a visitor opens the seller's shop page
    Then the shop header shows "Shop Alpha"
    And the storefront API returns the display name "Shop Alpha"
    When a visitor opens that listing
    Then the product page shop header shows "Shop Alpha" and links to the seller's shop

  # Needs a real BatchGetStorefronts failure: team-domain is stopped after the cart is seeded
  # (the cart itself is served by team-order), then restored in teardown.
  @destructive
  Scenario: Lookup failure does not break the page
    Given the seller sets the shop display name to "Shop Alpha"
    And a second seller sets the shop display name to "Shop Beta"
    And a buyer has one listing from each seller in the cart
    When team-domain is stopped so the batch lookup fails
    And the buyer opens the cart with the seeded session
    Then the cart still renders both items with the "Shop #" fallback header of each seller
