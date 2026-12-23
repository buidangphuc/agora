@tracking @analytics @overlay_ga4_relay_e2e
Feature: The GA4 relay claims an order in its ledger before sending and forgets an erased buyer
  The relay writes a claimed ledger row before the Measurement Protocol call, so an order that is
  already in the ledger is never sent again; a definite failure releases the claim so a dead-letter
  replay can send. A UserErased event deletes the erased buyer's client id mapping. The relay
  container, the GA4 MP mock and the Kafka topics are the ones of tracking/ga4_purchase_relay.feature.
  (change engagement-side-integrity)

  Background:
    Given the GA4 MP mock is listening and the relay targets it

  Scenario: AUE-41 UserErased deletes the relay mapping
    Given buyer "b1" emits consented events with GA client ids "222.2"
    When a UserErased event for buyer "b1" is consumed by the relay
    And order "o1" for buyer "b1" is paid with total 500000 and items "l1::1:500000"
    Then the GA4 mock receives 0 requests for order "o1"
