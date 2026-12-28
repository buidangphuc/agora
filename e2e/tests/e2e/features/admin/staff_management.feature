@admin @auth
Feature: Staff management
  The owner changes the groups and the accounts of the staff on the pages of the admin app, and the
  rights end with them (change staff-management). Every account, group and voucher is made by the
  scenario.

  Scenario: Group page: From the page to the smaller right
    Given a voucher exists
    And a voucher team member created through the gateway
    And the owner is signed in the admin app
    When the owner unticks "Tạo và sửa voucher" on the page of the group
    Then the member signs in again and sees the vouchers without a control

  Scenario: End employment: From the page to the refused call
    Given a voucher team member created through the gateway
    And the member's token is accepted
    And the owner is signed in the admin app
    When the owner ends the employment on the page of the person
    Then within 10 seconds the member's old token answers HTTP 401
    And the member cannot sign in

  Scenario: New password: On the page
    Given a voucher team member created through the gateway
    And the owner is signed in the admin app
    When the owner gives a new one-time password on the page of the person
    Then the page shows the password once
    And the member signs in with the new one-time password and must change it
