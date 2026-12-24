@tracking @analytics @overlay_ga4_relay_e2e @overlay_account_deletion
Feature: The GA4 relay forgets an erased buyer
  A UserErased event deletes the erased buyer's client id mapping in the relay. The buyer deletes the
  account through the gateway and the identity sweeper publishes the event, so the stack needs the
  short deletion window next to the relay overlay of tracking/ga4_purchase_relay.feature.
  An erased account cannot buy and an open order blocks the erasure, so no purchase can follow it
  through the API: the mapping row is read from a copy of the relay's store, and "a later purchase
  sends nothing" is proved by TestRelayErasedBuyerPurchaseSendsNothing (VERIFIED BY in the spec).
  (change engagement-side-integrity)

  Background:
    Given the GA4 relay is enabled and ready
    And the stack runs with the short deletion window override

  Scenario: AUE-41 UserErased deletes the relay mapping
    Given a seller with two published listings
    And buyer "b1" browses a listing with analytics consent and a GA client id
    And buyer "b2" browses a listing with analytics consent and a GA client id
    And "b1" is signed in with no obligations
    When "b1" requests account deletion with the correct password and the window passes
    Then the relay holds no GA client id of buyer "b1" and still holds the one of buyer "b2"
