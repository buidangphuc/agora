@seller @ui-seller
Feature: Price and stock of many products in one save
  The seller edits the product table and saves once. Every row has its own result. (spec ui-seller)

  Scenario: Three products are saved at once and one conflict stays on its row
    Given a logged in seller has three published products and opened the quick edit of the product table
    And the price of the third product was changed in another tab
    When the seller types a new price for all three products and saves
    Then the first two products are saved and the third shows the conflict and its stored price
    And the product page of the first product shows its new price
