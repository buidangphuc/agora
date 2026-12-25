@buyer
Feature: Product detail page - mobile buy bar
  The PDP (ui-phase-product-detail) shows one set of purchase buttons at a time: a sticky buy bar
  serves 375px, the inline buttons serve 1280px. Needs the local stack (a seeded seller and listing).

  @needsSeller
  Scenario: Only one set of purchase buttons is visible per breakpoint
    Given a buyer is logged in
    And a seeded listing with variants "128GB" at 1000000 and "256GB" at 1500000
    When the viewport is 375 pixels wide
    And the buyer opens the variant listing
    And the buyer scrolls to the reviews section
    Then the buy bar is visible with the price "1.000.000"
    And exactly one Thêm vào giỏ button is visible
    When the viewport is 1280 pixels wide
    Then no buy bar is visible
    And exactly one Thêm vào giỏ button is visible
