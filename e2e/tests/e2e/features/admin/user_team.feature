@admin @auth
Feature: User team
  A group of staff with user.view and user.set_status suspends a seller, and a member with user.view
  only reads the list (change kyc-user-rights). Every account and group is made by the scenario.

  Scenario: User team: Suspends a seller
    Given a seller to suspend
    And a user team member and a member with user.view only created through the gateway
    When the user team member suspends the seller on the users page
    Then the seller is suspended
    And the audit log names the user team member for the suspension
    And the member with user.view only sees the seller without the status form
    And the SetUserStatus call with that member's token answers HTTP 403
