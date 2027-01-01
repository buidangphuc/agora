@order @seller @buyer
Feature: A return names the lines that come back
  A return of goods brings its units back into the stock, a claim without goods brings none.
  (change lines-in-the-apps)

  Scenario: Return lines: One of two units comes back and is on sale again
    Given "b1" has a delivered order of 2 units, paid online
    When "b1" claims 1 unit as defective in the browser
    And the seller approves and refunds the claim
    And the seller says in the browser that 1 unit can be sold again
    Then the stock of the product is one higher than after the sale
    And the buyer and the seller read the product with 1 unit

  Scenario: Return lines: A parcel that never came is refunded without goods
    Given "b1" has a delivered order of 1 unit, paid online
    When "b1" claims all goods as not received, without goods
    And "b1" asks for a return of the same unit
    Then the return is refused with "CLAIMED_WITHOUT_GOODS"
    When the seller approves and refunds the claim
    Then the payment has the goods back and not the shipping fee
    And the stock of the product does not change
    And the seller is not asked what can be sold again
