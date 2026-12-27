@admin @auth
Feature: Staff groups
  The owner gives a group of people the rights of the vouchers, and a member of it can do that and
  nothing else (change staff-groups-voucher-team). Every account, group and voucher is made by the
  scenario.

  Scenario: Voucher team: From the group to the voucher
    Given the owner is signed in the admin app
    When the owner creates a voucher group and a member on the screens
    And the member signs in with the one-time password and sets a new one
    Then the member lands on the vouchers
    And the menu holds only "Voucher sàn"
    And the member creates a voucher and stops it

  Scenario: Voucher team: Everything else is refused
    Given a voucher team member created through the gateway
    When the member opens the admin app
    Then the pages "/admin/users" and "/admin/campaigns" say "Không có quyền"
    And the calls ListUsers, ListCampaigns and ResolvePayout with the member's token answer HTTP 403

  Scenario: Voucher team: The right is taken away
    Given a voucher team member created through the gateway
    And the member's token is accepted
    When the owner takes the group away
    Then within 10 seconds the member's old token answers HTTP 401
    And the audit log has the grant and the removal
