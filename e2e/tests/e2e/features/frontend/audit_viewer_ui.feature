@admin
Feature: Admin audit viewer in the browser (frontend-audit-viewer)
  /admin/audit lists audit events newest first, 20 per page, with filters kept in the URL. Events
  are seeded straight into audit_db with explicit timestamps (audit_support.seed_events) under
  per-run unique targets and actors; every assertion is on the rendered page.

  Scenario: Seeded events paginate end to end - Admin pages through 25 events
    Given I am logged in as a buyer via API
    When the visitor opens the audit page
    Then the audit page shows "Không có quyền" and no audit table
    And the gateway refuses that buyer the audit log with "permission_denied"
    Given 25 audit events seeded one second apart for one fresh target
    And an admin is logged in
    When the admin opens the audit page filtered to that target
    Then the audit table shows 20 rows with the newest event first and a next page link
    When the admin follows the next page link
    Then the audit table shows the remaining 5 events and no next page link
