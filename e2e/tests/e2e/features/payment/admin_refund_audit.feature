@fintech
Feature: An admin refund is audited before money moves
  A goodwill refund made by a principal holding payment.refund writes one audit event
  (order.goodwill_refund, target order/<order id>) and only then is decided; if the audit cannot be
  written the refund is refused with unavailable and nothing changes. A refund by the order's seller
  is neither audited nor dependent on audit. Refunds go through the gateway.
  (goodwill-refunds)

  Scenario: Admin refund is audited end to end
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has paid an order of "L" and the seller is credited
    And a logged-in admin
    When the admin refunds 200000 of the payment with refund id "rf-e2e-1"
    Then the call succeeds
    And the payment read by "b1" reads PARTIALLY_REFUNDED with a refunded amount of 200000
    And exactly one order.goodwill_refund audit event exists for the order with the admin as actor and metadata refund id "rf-e2e-1" and goods amount "200000"
