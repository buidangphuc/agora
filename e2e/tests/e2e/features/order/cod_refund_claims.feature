@order @integration
Feature: A refund claimed on a cash-on-delivery return is checked
  A seller reports the cash of a cash-on-delivery return as paid. The buyer is told and can
  dispute it.

  Scenario: COD claims: A disputed settlement reaches the admin end to end
    Given a seller who settled the cash return of a buyer outside the system
    When the buyer opens the returns of the order and reports "Chưa nhận được tiền"
    Then the admin finds the dispute of that order in the cases screen
    And the admin suspends that seller
