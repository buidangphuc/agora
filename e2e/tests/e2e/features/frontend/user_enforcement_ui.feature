@admin
Feature: Admin users page and login enforcement in the browser (frontend-user-enforcement)
  /admin/users lets an admin find a user and set a status; a suspended or banned user is refused
  at /login with one fixed text; a restricted seller sees a notice instead of a login loop.
  Scenario names echo the spec scenarios of openspec/changes/archive/2026-10-18-frontend-user-enforcement. Every
  refusal is paired with a positive control (the admin sees the page, the reinstated user logs in,
  the stored status is read back through the gateway) so it cannot pass vacuously.

  Scenario: Users UI: Admin suspends a buyer from the users page
    Given a freshly registered buyer for the users page
    And an admin is logged in
    When the admin opens the users page
    And the admin searches for that buyer's username
    Then the table shows that buyer with status "Hoạt động"
    When the admin submits "Tạm khóa" with reason "fraud" and an end time one hour ahead
    Then the users page shows the success message
    And the buyer's row reads "Tạm khóa" with that end time
    And the gateway reports the buyer as "suspended"

  Scenario: Users UI: Admin bans then reinstates a buyer
    Given a freshly registered buyer for the users page
    And an admin is logged in
    When the admin opens the users page
    And the admin searches for that buyer's username
    And the admin submits "Cấm" with reason "abuse" and no end time
    Then the buyer's row reads "Cấm"
    And the gateway reports the buyer as "banned"
    When the admin submits "Hoạt động" with reason "other" and no end time
    Then the buyer's row reads "Hoạt động"
    And the gateway reports the buyer as "active"
    When the buyer submits the correct password on the login page
    Then the browser leaves the login page
    And the header shows the signed-in state

  Scenario: Users UI: Suspended buyer cannot log in
    Given a freshly registered buyer for the users page
    And an admin has set that buyer to "suspended"
    When the buyer submits the correct password on the login page
    Then the login page shows the fixed refusal text
    And the browser is still on the login page
