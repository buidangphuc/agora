Feature: The gateway edge enforces a route policy
  team-gateway refuses to route internal-only RPCs, gates admin-only RPCs on the
  admin scope before forwarding, reports upstream failures without internal detail,
  rejects tokens without exp or sub and validates the request-id and idempotency
  headers. Defence in depth in front of each service's own checks.

  Scenario: Internal stock and voucher saga RPCs answer 501 at the edge
    Given a logged-in seller with a listing in stock
    When the seller calls ReserveStock, ReleaseStock, CommitReservation and ReleaseReservation through the gateway
    Then each call answers HTTP 501 with code unimplemented
    And the listing's stock is unchanged
    Given the seeded admin
    When the seller and the seeded admin call WriteAuditEvent through the gateway for a fresh target type
    Then the gateway answers HTTP 501 for each write
    And no audit event is stored for that target type

  Scenario: Admin may query the audit log
    Given the seeded admin
    When the seeded admin calls QueryAuditLog through the gateway
    Then the request succeeds with an events list
