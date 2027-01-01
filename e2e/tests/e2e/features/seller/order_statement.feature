@seller @fintech
Feature: The statement of an order
  (change seller-money-e2e-and-removals)

  Scenario: Order statement: A cash order says what the seller has in hand
    Given a seller with a listing "L" whose order pays 500000
    And a buyer "b1"
    And "b1" has received a cash order of "L"
    When the seller opens the order in the seller app
    Then the page says that 500000 in cash was received outside the wallet
    And a payment team member with payment.view reads the same by the id of the order
    And the statement has no entry and a net of 0
    And "b1" gets HTTP 404 for the statement
