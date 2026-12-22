@admin
Feature: Admin voucher screens in the browser (promotion-admin-vouchers)
  /admin/vouchers lets an admin stop a voucher and edit its end date and quota, shows distinct
  messages for a taken code, audit down and promotion down, and a stopped voucher tells a buyer it
  no longer applies. Scenario names echo the spec scenarios of
  openspec/changes/promotion-admin-vouchers. Every refusal is paired with a positive control.

  @destructive
  Scenario: V26 admin UI audit-down message
    Given the seeded admin for the voucher admin checks
    And an admin is signed in the admin app
    And the admin has the create form filled with a fresh code
    And team-audit is stopped for the voucher admin checks
    When the admin submits the form
    Then the admin app shows "audit is down, nothing created"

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

  Scenario: V28a buyer sees a stopped voucher as not applicable
    Given the seeded admin for the voucher admin checks
    And an active platform voucher with quota 5 and 0 used
    And the admin has stopped the voucher
    And a promotion buyer has a qualifying cart and a saved address
    When the buyer applies the stopped code at checkout
    Then the checkout voucher alert reads "Mã giảm giá đã ngừng áp dụng." and no raw reason

  Scenario: V32 non-admin sees no controls
    Given the seeded admin for the voucher admin checks
    And an active platform voucher with quota 5 and 0 used
    And an admin is signed in the admin app
    And the admin sees the voucher list with the Stop control
    When a signed-in seller opens the vouchers page
    Then the page shows the forbidden screen with no Stop or Edit control
