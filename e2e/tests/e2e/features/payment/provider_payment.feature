@order
Feature: Online payment through a provider
  OpenSpec change payment-provider-flow. Everything goes through the gateway. The mock provider signs
  its callback and sends it through the code that a real provider will use; the status check runs with
  the short timers of compose/standing.yaml.

  Scenario: Provider payment: two shops are paid with one attempt
    Given a provider buyer has an unpaid checkout with orders of two shops
    When the provider buyer starts one payment for both orders
    Then the attempt asks for the total of both orders
    When the provider buyer pays at the mock provider
    Then both provider orders become paid

  Scenario: Provider payment: a repeated callback settles once
    Given a provider buyer has an unpaid checkout with orders of two shops
    When the provider buyer starts one payment for both orders
    And the provider buyer pays at the mock provider
    And the same callback arrives again at the gateway
    Then the callback is answered with 200
    And both provider orders become paid
    And the attempt stays settled

  Scenario: Provider payment: a changed signature is refused
    Given a provider buyer has an unpaid checkout with orders of two shops
    When the provider buyer starts one payment for both orders
    And the provider refuses the payment
    And the callback arrives at the gateway as a paid one
    Then the callback is answered with 400
    And both provider orders stay unpaid

  Scenario: Provider payment: a lost callback is found by the status check
    Given a provider buyer has an unpaid checkout with orders of two shops
    When the provider buyer starts one payment for both orders
    And the provider buyer pays but the callback is lost
    Then both provider orders become paid

  Scenario: Provider payment: a cancelled order does not stop the other one
    Given a provider buyer has an unpaid checkout with orders of two shops
    When the provider buyer starts one payment for both orders
    And the provider buyer cancels the second order
    And the provider buyer pays at the mock provider
    Then the first provider order becomes paid and the second stays cancelled
