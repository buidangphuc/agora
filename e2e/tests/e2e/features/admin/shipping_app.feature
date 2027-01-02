@admin @auth
Feature: Shipping app
  The shipping app opens for a staff account that may see parcels and for no other one
  (change shipping-app). Every account and group is made by the scenario.

  Scenario: Shipping app: Only an account that may see parcels gets in
    Given a staff member without the right to see parcels
    And a staff member with the right to see parcels
    Then the shipping app says "Không có quyền" to the first member
    And the shipping app shows "Tổng quan" to the second member

  Scenario: Shipping app: The menu marks the page
    Given a staff member with the right to see parcels
    When the member opens "Kiện hàng" from the menu of the shipping app
    Then the shipping menu marks "Kiện hàng" as the current page
