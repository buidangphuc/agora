@tracking @analytics @overlay_ga4_relay_e2e
Feature: GA4 server-side purchase relay
  A relay consumes OrderPaidEvent from order.events, resolves the buyer's last consented GA4 client
  id from analytics.events and posts one Measurement Protocol purchase per paid order to a GA4 MP
  mock (the relay is pointed at the mock; no request leaves the stack to Google).
  Users, listings, the tracking beacon, the order and its payment all go through the gateway.
  Stack: the relay container (GA4_RELAY_CONTAINER, default agora-ga4-relay-1, gRPC probes at GA4_RELAY_GRPC_ADDR) runs with
  GA4_ENDPOINT=http://host.docker.internal:<GA4_MOCK_PORT>/mp/collect and the secret set.
  "Mapping expires" and "Forged OrderPaidEvent ..." are verified outside e2e (not-testable, VERIFIED BY in the spec).

  Background:
    Given the GA4 MP mock is listening and the relay targets it

  # ── Client id mapping ────────────────────────────────────────────────

  Scenario: Paid order is relayed
    Given a seller with two published listings
    And buyer "b1" browses a listing with analytics consent and a GA client id
    When buyer "b1" places order "o1" for both listings and pays it
    Then the GA4 mock receives exactly 1 request for order "o1"
    And the request for order "o1" has the GA client id of buyer "b1"
    And the request for order "o1" has one purchase event with the id, currency, total and items of the order that the API returned
    And the request for order "o1" body and URL contain none of "buyer_id, user_id, email, phone" and no account or contact data of buyer "b1"
    And the URL of the request for order "o1" carries measurement_id and api_secret only
