@seller @fintech
Feature: A sale is paid out only when its order can no longer be returned
  The proceeds of an order are held until its return window has ended and no return is open.
  (payout-after-returns)

  Scenario: Payout hold: From the sale to the payout
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has paid an order of "L" and the seller is credited
    And the seller is verified through the KYC RPCs
    When the seller asks for a payout of 100000
    Then the payout is refused because the money is held
    When the order of "L" is shipped, delivered and completed and its return window ends
    And the seller asks for a payout of 100000
    Then the payout is accepted
