@order
Feature: The saga view and ForceFailSaga describe what actually happened to an order
  GetSagaState is built from persisted order, reservation and payment facts, and ForceFailSaga
  validates its step and answers honestly.
  (port-order-inventory-correctness / order-read-access)

  Scenario: A paid order's saga view shows the payment time
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"
    And "b1" has a Paid order for 2 of "L"
    When "b1" reads the saga view of the order
    Then saga step 3 is SUCCESS
    And saga step 3 carries a timestamp
    And the saga view reports no compensation

  Scenario: A clean force-fail reports success
    Given a seller "sa" who owns a listing "L" with stock 10
    And a buyer "b1"
    And "b1" has a Pending order for 2 of "L"
    When the admin calls ForceFailSaga with fail_step "payment" on the order
    Then ForceFailSaga reports success
    And the order read by "b1" is Cancelled
    And the returned saga view is compensated
    And the stock of "L" is back to 10
