@buyer @order
Feature: Buyer order detail - anatomy, tabs, cancel, timeline and exception pages
  OpenSpec change ui-phase-orders, /account/orders/[id]. Orders are seeded through the
  gateway; shipments and saga failures come from the real order service.

  Scenario: Cancelling from the detail really cancels
    Given a d2 buyer has a single pending order
    When the d2 buyer opens the order detail
    And the d2 buyer confirms the cancellation of the detail Modal
    Then the cancel action was sent once, a success toast shows and the header badge reads "Đã hủy"
