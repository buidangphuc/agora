@buyer
Feature: Cart page - shop groups, mutations and the voucher modal
  OpenSpec change ui-phase-cart-checkout, cart page. Preconditions are seeded through the
  gateway by the principal the browser is logged in as; no real payment data is involved.

  Scenario: Items from two shops render as two groups
    Given a d2 buyer has a cart with one item from each of the shops "Shop Alpha, Shop Beta"
    When the d2 buyer opens the cart
    Then the cart shows one group per shop, each with only its own item, and the subtotal is their sum
    And the group header shows "Shop Alpha" linking to the shop page and not "Shop #"

  Scenario: Increasing quantity shows pending and then the new total
    Given a d2 buyer has a cart with one item priced 300000 and stock 50
    When the d2 buyer opens the cart
    And the d2 buyer increases the quantity watching for pending state
    Then the quantity, line total and subtotal show the server values for quantity 2

  Scenario: Valid code applies a discount
    Given a d2 buyer has a cart with one item priced 300000 and stock 50
    When the d2 buyer opens the cart
    And the d2 buyer opens the voucher modal
    And the d2 buyer applies the code "SAVE10" in the voucher modal
    Then the modal closes, a success toast shows and the discount row and total reflect the server amount

  Scenario Outline: A refused voucher shows its Vietnamese text in the cart dialog
    Given a d2 buyer has a cart with one item priced 300000 and stock 50
    And a platform voucher that is refused as "<voucher>"
    When the d2 buyer opens the cart
    And the d2 buyer opens the voucher modal
    And the d2 buyer applies that code in the voucher modal
    Then the voucher modal stays open with the refusal "<text>"

    Examples:
      | voucher       | text                                                 |
      | expired       | Mã giảm giá đã hết hạn.                              |
      | below-minimum | Đơn hàng chưa đạt giá trị tối thiểu của mã giảm giá. |
