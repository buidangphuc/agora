@tracking @analytics
Feature: The GA4 relay claims an order in its ledger before sending and forgets an erased buyer
  The relay writes a claimed ledger row before the Measurement Protocol call, so an order that is
  already in the ledger is never sent again; a definite failure releases the claim so a dead-letter
  replay can send. A UserErased event deletes the erased buyer's client id mapping. The relay
  container, the GA4 MP mock and the Kafka topics are the ones of tracking/ga4_purchase_relay.feature.
  (change engagement-side-integrity)

  Background:
    Given the GA4 MP mock is listening and the relay targets it

  Scenario: An order already in the ledger is never sent
    Given buyer "b1" emits consented events with GA client ids "222.2"
    When order "o1" for buyer "b1" is paid with total 500000 and items "l1::1:500000"
    And the GA4 mock has received 1 request for order "o1"
    And the same OrderPaidEvent for order "o1" and buyer "b1" is delivered 2 times
    And the relay is killed and restarted
    And the same OrderPaidEvent for order "o1" and buyer "b1" is delivered 1 times
    Then the GA4 mock receives exactly 1 request for order "o1"

  Scenario: A dead-letter replay sends after a definite failure
    Given buyer "b1" emits consented events with GA client ids "222.2"
    And the GA4 mock answers order "o3" with "400"
    When order "o3" for buyer "b1" is paid with total 500000 and items "l1::1:500000"
    And the GA4 mock has received 1 request for order "o3"
    Then order "o3" reaches the relay DLQ
    When the GA4 mock recovers for order "o3"
    And the relay DLQ record of order "o3" is redriven to order.events
    Then the GA4 mock receives exactly 2 requests for order "o3"
    And the last request for order "o3" was answered 2xx

  Scenario: AUE-41 UserErased deletes the relay mapping
    Given buyer "b1" emits consented events with GA client ids "222.2"
    When a UserErased event for buyer "b1" is consumed by the relay
    And order "o1" for buyer "b1" is paid with total 500000 and items "l1::1:500000"
    Then the GA4 mock receives 0 requests for order "o1"
