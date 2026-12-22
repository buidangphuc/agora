@buyer @order
Feature: Buyer returns - request Modal, validation, failure and status badges
  OpenSpec change ui-phase-orders. Paid orders use the mock payment; the seller moves the
  return through the gateway. The slow server is simulated by delaying the server action.

  Scenario: Submitting a valid return
    Given a d2 buyer has a completed paid order
    When the d2 buyer opens the order detail
    And the d2 buyer opens the return Modal
    And the d2 buyer chooses the reason "changed_mind" and submits while the server is slow
    Then the submit button is busy and the fields are disabled
    And the Modal closes, a success toast shows and the returns tab shows a pending badge
