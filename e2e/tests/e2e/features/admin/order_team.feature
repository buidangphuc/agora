@admin @auth
Feature: Order team
  A group of staff with the rights of the orders finds an order it did not know, ships it and decides a
  return, and nothing else (change order-team-rights). Every account, group, listing, order and return
  is made by the scenario.

  Scenario: Order team: From an unknown order to a decided return
    Given a seller has a paid order and a waiting return
    And an order team member created through the gateway
    When the member filters the order list by the seller
    And the member opens the paid order and ships it
    And the member approves the waiting return in the queue
    Then the order is shipped and the return is approved
    And the audit log names the member for the opened order, the shipment and the return

  Scenario: Order team: Closed doors
    Given a seller has a paid order and a waiting return
    And an order team member created through the gateway
    When the member opens the admin app
    Then the page "/admin/vouchers" says "Không có quyền"
    And the calls DeactivateVoucher, ForceFailSaga and ResolveSellerCodFlag with the member's token answer HTTP 403
