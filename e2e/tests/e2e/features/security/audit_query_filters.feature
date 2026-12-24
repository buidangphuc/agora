Feature: Audit log query filters
  An admin can narrow QueryAuditLog by target id, action and time range through the
  gateway. Scenario names echo the spec scenarios of openspec/changes/archive/2026-10-18-audit-query-filters.
  Rows are seeded straight into audit_db with a fresh target per scenario.

  @destructive
  Scenario: The audit helper restarts audit after a stop (Helper restarts audit after a stop)
    Given the seeded admin
    When audit is stopped through the helper
    And the scenario teardown runs
    Then a later admin QueryAuditLog through the gateway returns HTTP 200
    When audit is stopped through the helper
    And audit is started again through the helper
    Then a later admin QueryAuditLog through the gateway returns HTTP 200
    And stopping audit twice through the helper is harmless

  @destructive
  Scenario: The audit helper fails clearly while audit is down (Query fails clearly while audit is down)
    Given the seeded admin
    And a fresh target "A" with 2 events and a fresh target "B" with 1 event
    When audit is stopped through the helper
    Then the helper query raises AuditUnavailable instead of returning an empty list
    And the helper events_for raises AuditUnavailable instead of returning an empty list
