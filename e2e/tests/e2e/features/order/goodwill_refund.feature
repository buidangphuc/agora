@order @fintech @integration
Feature: Staff give money back for an order without a request of the buyer
  A goodwill refund of a cash-on-delivery order is a claim on the cash that the seller owes.
  Staff write it on the admin order page and the buyer follows it in the buyer app. (goodwill-refunds)

  Scenario: Goodwill: Staff refund a cash order and the buyer confirms
    Given a completed cash order of a buyer
    And a staff member with order.view, payment.view and payment.refund
    When the staff member refunds 20000 of the goods on the order page
    Then the buyer reads "Hoàn tiền thiện chí" on the returns of the order
    When the seller reports the cash of the goodwill refund as paid
    And the buyer confirms in the browser that the cash arrived
    Then the claim of the goodwill refund is done
