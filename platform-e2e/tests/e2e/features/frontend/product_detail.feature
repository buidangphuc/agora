@buyer
Feature: Product detail page - variants, purchase feedback, mobile buy bar and anchors
  The PDP is rebuilt on the core components (ui-phase-product-detail). Variant
  selection lives in the URL and drives price and stock; Thêm vào giỏ / Mua ngay
  give pending, disabled and toast feedback; a sticky buy bar serves 375px; the
  body is stacked sections with an anchor nav; an unknown id renders a product
  not-found result. Needs the local stack (a seeded seller and listing).

  @needsSeller
  Scenario: Add to cart shows pending then success
    Given a buyer is logged in
    And a seeded listing with variants "128GB" at 1000000 and "256GB" at 1500000
    When the buyer opens the variant listing
    And the add-to-cart request is slowed down
    And the buyer increases the quantity 1 times
    And the buyer clicks Thêm vào giỏ
    Then both purchase buttons are disabled and the clicked one is busy
    And a toast "Đã thêm 2 sản phẩm vào giỏ hàng" appears
    And both purchase buttons are enabled again
    And the cart counter shows 2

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
