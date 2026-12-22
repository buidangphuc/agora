@order
Feature: team-order answers whether a buyer has a completed order, to internal callers only
  OrderService.HasCompletedOrder returns has_completed = true iff the buyer has at least one order
  in status Completed, whoever completed it. Only a SERVICE principal holding order.read may call
  it; users, admins and scope-less services are refused, and the gateway never routes it.
  (order-has-completed-order, initiative q7-q37-referral-welcome)

  Scenario: Buyer with a completed order
    Given a seller "sa" with a stocked listing "L"
    And a buyer "b1"
    And "b1" has a completed order for "L"
    When a service principal with order.read asks whether "b1" has a completed order
    Then the lookup succeeds with has_completed true
