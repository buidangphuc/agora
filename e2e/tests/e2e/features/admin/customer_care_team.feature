@admin @auth
Feature: Customer care team
  A group of staff with the dispute permissions reads the disputes and the customer page, and another
  team cannot (change customer-care-rights). Every account, group, order and dispute is made by the
  scenario.

  Scenario: Customer care team: Decides a dispute
    Given a buyer with an open dispute created through the gateway
    And a customer care member with "dispute.view dispute.decide user.view order.view"
    When the care member opens the customer page of the buyer
    Then the customer page shows the account, the order and the dispute of the buyer
    When the care member opens the dispute from the customer page
    And the care member rules for the seller
    Then the dispute is resolved for the seller
    And audit names the care member for the decision

  Scenario: Customer care team: Another team is refused
    Given a voucher team member created through the gateway for the care check
    Then the dispute page says "Không có quyền" to the voucher member
    And the voucher member's ListDisputes call answers HTTP 403

  Scenario: Customer care team: A customer page without the order part
    Given a buyer with an open dispute created through the gateway
    And a customer care member with "dispute.view user.view"
    When the care member opens the customer page of the buyer
    Then the customer page shows the account and the dispute of the buyer and no order part
