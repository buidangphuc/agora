@order
Feature: Refunds go back through the provider
  OpenSpec change provider-refunds. Everything goes through the gateway. The refund is
  sent by the sweep of payment, every 2 s with compose/standing.yaml.

  Scenario: Provider refund: a cancelled paid order is sent back
    Given a refund buyer has paid an online order at the mock provider
    When the refund buyer cancels the paid order
    Then the payment lists one refund of the whole amount that the provider confirmed
