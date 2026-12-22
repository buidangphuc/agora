@buyer @order
Feature: Buyer order row actions - reorder and cancel with pending feedback
  OpenSpec change ui-phase-orders. A slow server is simulated in the browser by delaying the
  Next server-action POST; failures are provoked by real stack state changes.

  Scenario: Reordering shows pending then success
    Given a d2 buyer has a single pending order
    When the d2 buyer opens the orders list
    And the d2 buyer presses "Mua lại" on the first order while the server is slow
    Then the reorder button is busy, disabled and keeps its width
    And a success toast shows and the buyer lands on the cart holding the order's item
