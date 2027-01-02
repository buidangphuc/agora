@buyer
Feature: Checkout wizard - shell, URL state, address, shipping, payment and summary
  OpenSpec change ui-phase-cart-checkout, checkout wizard. Seeded through the gateway; the
  order paths use COD or the mock payment, never real payment data.

  Scenario: Browser back returns to the previous step
    Given a d2 buyer has a cart with one item priced 300000 and stock 50
    When the buyer opens the checkout page
    And the buyer goes to the "payment" checkout step
    And the buyer uses the browser back button
    Then the shipping step is shown with the selections preserved

  Scenario: Mobile summary bar and drawer
    Given a d2 buyer has a cart with one item priced 300000 and stock 50
    When the buyer sets the viewport to 375 by 812
    And the buyer opens the checkout page
    Then a sticky bottom bar shows the total and the primary action
    When the buyer goes to the "payment" checkout step
    Then the payment cards fit the viewport without horizontal scroll
    When the buyer taps "Chi tiết" in the bottom bar
    Then a drawer shows the full breakdown without horizontal scroll

  Scenario: Desktop shows a sticky summary
    Given a d2 buyer has a cart with one item priced 300000 and stock 50
    When the buyer sets the viewport to 1280 by 720
    And the buyer opens the checkout page
    And the buyer scrolls the page down
    Then the order summary is sticky and still visible in the right column

  Scenario: Applying a voucher does not shift the layout
    Given a d2 buyer has a cart with one item priced 300000 and stock 50
    When the buyer opens the checkout page
    And the buyer goes to the "payment" checkout step
    And the buyer applies the code "SAVE10" on the payment step
    Then the continue action and the total row did not move

  Scenario Outline: A refused voucher shows its Vietnamese text at checkout
    Given a d2 buyer has a cart with one item priced 300000 and stock 50
    And a platform voucher that is refused as "<voucher>"
    When the buyer opens the checkout page
    And the buyer goes to the "payment" checkout step
    And the buyer applies that code on the payment step
    Then the platform voucher field shows the refusal "<text>" and no discount

    Examples:
      | voucher       | text                                                 |
      | expired       | Mã giảm giá đã hết hạn.                              |
      | below-minimum | Đơn hàng chưa đạt giá trị tối thiểu 999.000.000đ của mã giảm giá. |
