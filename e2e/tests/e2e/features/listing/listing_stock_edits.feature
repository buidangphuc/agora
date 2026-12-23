@seller
Feature: Listing stock changes only through explicit deltas
  UpdateListing ignores Listing.stock for an existing listing and adds stock_delta to the stored
  stock in the same transaction; a refused update writes nothing; a variant that holds an active
  reservation cannot be removed and only a published listing can be reserved.
  (listing-stock-and-tracking-integrity / listing-stock-edits, inventory-reservations)

  Scenario: A stale edit form does not restore sold stock
    Given a seller "s1" who owns a listing "L" with stock 10
    And a buyer "b1"
    And "b1" has 3 of "L" in the cart
    When "b1" checks out
    And "s1" edits the title of "L" while sending the stale stock 10
    Then the call succeeds
    And the stock of "L" is 7
    And the title of "L" is the new title

  Scenario: A non-published listing cannot be reserved
    Given a seller "s1" who owns a listing "L" with stock 5
    And a buyer "b1"
    And "b1" has 1 of "L" in the cart
    When "s1" moves "L" to draft
    And "b1" checks out
    Then the call fails
    And the owner "s1" reads the stock of "L" as 5
