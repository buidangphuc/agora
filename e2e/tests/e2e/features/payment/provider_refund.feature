@order
Feature: Refunds go back through the provider
  OpenSpec change provider-refunds. Everything goes through the gateway. The mock provider refuses a
  refund whose amount ends in 911 ten times; the waits between tries are those of compose/standing.yaml.

  Scenario: Provider refund: a cancelled paid order is sent back
    Given a refund buyer has paid an online order at the mock provider
    When the refund buyer cancels the paid order
    Then the payment lists one refund of the whole amount that the provider confirmed

  Scenario: Provider refund: a second payment goes back in full
    Given a refund buyer has paid an online order at the mock provider
    When the refund buyer pays the same attempt again
    Then the admin list shows the second payment as returned and the order stays paid

  Scenario: Provider refund: a refused refund waits for an admin and succeeds after a retry
    Given a refund buyer has paid an online order at the mock provider
    When the seller refunds 911 of the order
    Then the admin list shows the refund as failed
    When the admin sends the refund again
    Then the provider confirms the refund
