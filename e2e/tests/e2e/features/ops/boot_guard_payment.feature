@fintech @integration
Feature: payment refuses to boot with mock payments in a shared environment
  Run as a black box: the real payment image is started on its own (docker run
  --rm, not touching the running stack) with ENV=production and MOCK_DATA=payment-provider.

  Scenario: payment refuses mock payments in production
    When the payment image is started with ENV "production" and MOCK_DATA "payment-provider"
    Then the process exits non-zero
    And its log names MOCK_DATA
