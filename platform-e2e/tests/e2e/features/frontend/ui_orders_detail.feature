@buyer @order
Feature: Buyer order detail - anatomy, tabs, cancel, timeline and exception pages
  OpenSpec change ui-phase-orders, /account/orders/[id]. Orders are seeded through the
  gateway; shipments and saga failures come from the real order service.

  Scenario: The detail shows header, progress, descriptions, items and tabs
    Given a d2 buyer has a single shipped order
    When the d2 buyer opens the order detail
    Then the detail shows the breadcrumb, id, shipped badge and total, the progress step, the descriptions, the items table and the active timeline tab

  Scenario: Cancelling from the detail really cancels
    Given a d2 buyer has a single pending order
    When the d2 buyer opens the order detail
    And the d2 buyer confirms the cancellation of the detail Modal
    Then the cancel action was sent once, a success toast shows and the header badge reads "Đã hủy"
