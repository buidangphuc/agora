@order @integration
Feature: The nightly check names what order and payment disagree about
  OpenSpec change money-reconciliation. The command of the job runs in the container of payment.

  Scenario: Reconciliation job: A payment whose order stayed behind is listed until the order follows
    Given a new seller with a listing "L" priced 300000
    And "b1" pays an order of 1 unit of "L"
    And the check of today lists nothing for that order
    When that order falls back to PENDING in its database
    Then the check of today lists that order under "payment_order"
    When that order is PAID again in its database
    Then the check of today lists nothing for that order
