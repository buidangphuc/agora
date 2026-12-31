@seller
Feature: The seller handles returns and sees the refund the payment applied
  The seller approves, rejects and refunds an order's returns from the order page and sees what the
  payment actually applied; the buyer follows the return without a refund control.
  (payment-refund-model / seller-return-refund-ui)

  Scenario: The seller refunds an approved return and it reads refunded
    Given a seller with a listing whose order pays 500000
    And "b1" has paid an order of the listing and the seller is credited
    And "b1" requests the return "R1" of 200000
    When the seller opens the returns tab of the order
    And the seller clicks "Duyệt" on the return "R1"
    Then the return "R1" reads "Đã duyệt" and offers the actions "Hoàn tiền, Từ chối"
    When the seller reloads the page
    Then the return "R1" reads "Đã duyệt" and offers the actions "Hoàn tiền, Từ chối"
    When the seller clicks "Hoàn tiền" on the return "R1" and confirms
    Then the return "R1" reads "Đã chấp nhận hoàn tiền" and offers the actions ""
    And within the settle window the payment read by "b1" is PARTIALLY_REFUNDED with 200000 refunded
    When "b1" opens the returns tab of the order
    And the page is reloaded
    Then the return "R1" reads "Đã chấp nhận hoàn tiền" on the buyer's page
    And the buyer's page has no "Hoàn tiền" button
