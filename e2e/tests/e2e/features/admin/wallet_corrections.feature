@admin @fintech
Feature: Staff correct a wallet and end a debt
  (change seller-money-e2e-and-removals)

  Scenario: Wallet corrections: A correction opens a debt and a write-off closes it
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has paid an order of "L" and the seller is credited
    And a wallet team member with wallet.view and wallet.adjust created through the gateway
    Then a member with wallet.view alone gets HTTP 403 for a correction of the sale
    And the seller's balance is 475000
    When the member takes 495000 out of the wallet by correcting the sale
    Then the seller reads a debt of 20000 from a correction of that order
    When the member writes off the debt of 20000 on the page of debts
    Then the seller's balance is 0
    And the seller reads no debt
    And the seller is told once of the debt and once of its end, and not of a correction
    And audit names the member for both
