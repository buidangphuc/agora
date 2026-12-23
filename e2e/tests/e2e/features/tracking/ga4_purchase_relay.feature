@tracking @analytics @overlay_ga4_relay_e2e
Feature: GA4 server-side purchase relay
  A relay consumes OrderPaidEvent from order.events, resolves the buyer's last consented GA4 client
  id from analytics.events and posts one Measurement Protocol purchase per paid order to a GA4 MP
  mock (the relay is pointed at the mock; no request leaves the stack to Google).
  Stack: the relay container (GA4_RELAY_CONTAINER, default agora-ga4-relay-1, gRPC probes at GA4_RELAY_GRPC_ADDR) runs with
  GA4_ENDPOINT=http://host.docker.internal:<GA4_MOCK_PORT>/mp/collect and the secret set;
  scenarios that pre-seed mappings wait GA4_MAPPING_SETTLE_S for the pipeline to catch up.
  "Mapping expires" and "Forged OrderPaidEvent ..." are verified outside e2e (not-testable, VERIFIED BY in the spec).

  Background:
    Given the GA4 MP mock is listening and the relay targets it

  # ── Client id mapping ────────────────────────────────────────────────

  Scenario: Paid order is relayed
    Given buyer "b1" emits consented events with GA client ids "222.2"
    When order "o1" for buyer "b1" is paid with total 500000 and items "l1::2:200000,l2::1:90000"
    Then the GA4 mock receives exactly 1 request for order "o1"
    And the request for order "o1" has client id "222.2"
    And the request for order "o1" has one purchase event with transaction id "o1", currency "VND", value 500000 and 2 items each with item id, quantity and price
    And the request for order "o1" body and URL contain none of "buyer_id, user_id, email, phone"
    And the URL of the request for order "o1" carries measurement_id and api_secret only
