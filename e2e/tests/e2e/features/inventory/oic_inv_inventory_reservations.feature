@order
Feature: Stock reservations have one lifecycle owned by listing
  A checkout holds the ordered quantity once, a placed order keeps it after the reservation
  TTL, and a failed checkout or a cancelled order returns it exactly once. Stock is observed
  through the gateway (GetListing) because the reservation RPCs are not routed at the edge.
  Scenarios that wait out the reservation TTL need the short-TTL overlay
  e2e/compose/standing.yaml (RESERVATION_TTL=20s,
  RESERVATION_SWEEP_INTERVAL=2s on listing and order); they run in the serial/overlay
  lane only.

  # overlay: e2e/compose/standing.yaml
  @destructive
  Scenario: A placed order keeps its stock after the reservation TTL
    Given the reservation sweep wait fits the run
    And a seller with a listing whose stock is 10
    And a buyer with a saved address
    When the buyer checks out quantity 2 of the listing through the gateway
    And more than the reservation TTL plus two sweep intervals of both services pass
    Then the listing's stock read through the gateway is 8
    And the buyer's order is still Pending
