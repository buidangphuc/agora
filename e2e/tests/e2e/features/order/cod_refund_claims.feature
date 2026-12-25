@order @integration
Feature: A refund claimed on a cash-on-delivery return is checked
  A seller closes a cash-on-delivery return as refunded outside the system. The buyer is told and
  can dispute it, and a seller who does it often gets a flag that an admin decides on.

  Scenario: COD claims: A disputed settlement reaches the admin end to end
    Given a seller who settled the cash return of a buyer outside the system
    When the buyer opens the returns of the order and reports "Chưa nhận được tiền"
    Then the admin finds the dispute of that order in the cases screen
    And the admin suspends that seller

  Scenario: COD claims: Five settlements raise a flag end to end
    Given a seller who settled the cash returns of 5 orders outside the system
    When an admin lists the open seller flags
    Then the flag of that seller counts 5 settled orders
    When the admin dismisses that flag with the note "Shop hàng tươi sống"
    Then the seller has no open flag
