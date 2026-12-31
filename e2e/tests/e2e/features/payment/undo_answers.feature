@fintech
Feature: Payment books what order decided and answers it
  A refund that Agora bears goes back to the buyer and costs the seller nothing: his wallet shows the deduction and the
  compensation, and his balance stays. Refunds go through the gateway.
  (undo-booking)

  Scenario: Undo answers: Agora bears a refund and the seller keeps his money
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has paid an order of "L" and the seller is credited
    And a logged-in admin
    When the admin gives 200000 of the goods back with Agora as the bearer
    Then the call succeeds
    And the payment read by "b1" reads PARTIALLY_REFUNDED with a refunded amount of 200000
    And the seller's ledger shows the refund deduction and Agora's compensation for it
    And the seller's balance is what it was before the refund
