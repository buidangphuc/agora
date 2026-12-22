Feature: Audit log query filters
  An admin can narrow QueryAuditLog by target id, action and time range through the
  gateway. Scenario names echo the spec scenarios of openspec/changes/archive/2026-10-18-audit-query-filters.
  Rows are seeded straight into audit_db with a fresh target per scenario.

  Scenario: An admin filters the audit log by target (Target id and target type narrow to one target)
    Given the seeded admin
    And a fresh target "A" with 2 events and a fresh target "B" with 1 event
    When the admin queries the audit log for target "A"
    Then exactly the 2 events of target "A" are returned, newest first
    And the page total is 2

  @destructive
  Scenario: The audit helper restarts team-audit after a stop (Helper restarts team-audit after a stop)
    Given the seeded admin
    When team-audit is stopped through the helper
    And the scenario teardown runs
    Then a later admin QueryAuditLog through the gateway returns HTTP 200
    When team-audit is stopped through the helper
    And team-audit is started again through the helper
    Then a later admin QueryAuditLog through the gateway returns HTTP 200
    And stopping team-audit twice through the helper is harmless

  @destructive
  Scenario: The audit helper fails clearly while team-audit is down (Query fails clearly while team-audit is down)
    Given the seeded admin
    And a fresh target "A" with 2 events and a fresh target "B" with 1 event
    When team-audit is stopped through the helper
    Then the helper query raises AuditUnavailable instead of returning an empty list
    And the helper events_for raises AuditUnavailable instead of returning an empty list
