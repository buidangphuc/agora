@admin
Feature: Admin voucher screens in the browser (promotion-admin-vouchers)
  /admin/vouchers lets an admin stop a voucher and edit its end date and quota. Scenario names echo
  the spec scenarios of openspec/changes/promotion-admin-vouchers.

  Scenario: V28 stop from the list
    Given the seeded admin for the voucher admin checks
    And an active platform voucher with quota 5 and 0 used
    And an admin is signed in the admin app
    And the admin opens the detail screen of that voucher
    When the admin has the edit form filled with quota 8
    And the admin submits the form
    Then the detail screen shows quota 8 and the new end date
    Given the admin has the stop dialog open on that voucher
    When the admin submits the form
    Then after a refresh the voucher row shows status "stopped"
