@order @seller
Feature: The cash of a returned cash-on-delivery order is settled between the two parties
  The seller decides the refund and reports the cash; the buyer confirms it. Each reads in their
  own app what the other wrote. (change undo-record, cash-refund-claims)

  Scenario: Cash refund: The seller pays and the buyer confirms
    Given a seller and "b1" with the return "R1" of 100000 on a cash-on-delivery order
    When the seller opens the returns tab of the order
    And the seller clicks "Duyệt" on the return "R1"
    And the seller clicks "Hoàn tiền" on the return "R1" and confirms
    And the seller clicks "Đã trả" on the return "R1" and confirms
    And "b1" opens the returns tab of the order
    And the buyer confirms that the cash arrived
    And the page is reloaded
    Then the buyer reads "Đã xong khoản tiền mặt" and has no button for the cash
    When the seller opens the returns tab of the order
    Then the seller reads "Đã xong khoản tiền mặt" on the return "R1" and it offers the actions ""
