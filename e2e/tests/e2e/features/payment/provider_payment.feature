@order
Feature: Online payment through a provider
  OpenSpec change payment-provider-flow. Everything goes through the gateway. The mock provider signs
  its callback and sends it through the code that a real provider will use.

  Scenario: Provider payment: two shops are paid with one attempt
    Given a provider buyer has an unpaid checkout with orders of two shops
    When the provider buyer starts one payment for both orders
    Then the attempt asks for the total of both orders
    When the provider buyer pays at the mock provider
    Then both provider orders become paid

  Scenario: Provider payment: a cancelled order does not stop the other one
    Given a provider buyer has an unpaid checkout with orders of two shops
    When the provider buyer starts one payment for both orders
    And the provider buyer cancels the second order
    And the provider buyer pays at the mock provider
    Then the first provider order becomes paid and the second stays cancelled
