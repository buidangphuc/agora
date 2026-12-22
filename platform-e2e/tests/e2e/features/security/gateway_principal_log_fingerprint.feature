Feature: The gateway logs a keyed principal fingerprint, never the raw id
  Every edge.request line in the team-gateway container log carries principal_kind and, for an
  authenticated caller, a keyed principal_fp; the raw principal id never appears in the log.
  Change: gateway-principal-log-fingerprint (initiative p10-backend-gaps).

  Scenario: GW-FP-14 e2e-observable gateway log check
    Given a freshly registered user
    When the user calls an authenticated listing route with a fresh X-Request-Id
    Then the gateway log has an edge.request line for that request id
    And that line has principal_kind "user" and a 12 lowercase hex principal_fp
    And that line has no principal key
    And the gateway log since the scenario started does not contain the user's id
