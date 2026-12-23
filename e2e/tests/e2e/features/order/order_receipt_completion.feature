@order
Feature: A shipped order completes by buyer confirmation or by itself, and returns follow a window
  The buyer confirms receipt of a shipped order (ConfirmReceipt); an unconfirmed shipped order
  completes by itself after the auto-complete window unless a return is still open. Completion
  opens a return window and emits one OrderCompleted. A return is accepted only on a shipped
  order or inside the window, emits one ReturnRequested, and a return the seller never answers is
  approved by the system. Payment (or COD placement) stamps the seller ship-by deadline.
  (order-receipt-completion, initiative q10-order-lifecycle; e2e overlay: auto-complete 12s,
  return window 20s, return auto-approve 30s, ship-by 60s, sweep every 2s)

  Scenario: Order receipt: Buyer confirms a shipped order
    Given a seller "sa" with a listing "L" priced 600000
    And a buyer "b1"
    And "b1" has a shipped order paid online for "L"
    When "b1" confirms receipt of the order
    Then the call succeeds
    And the order reads Completed with completed_at set, no auto_complete_at and the configured return window
    And exactly one OrderCompleted is published for the order with completed_by BUYER
    And that OrderCompleted carries the order total, completed_at, return_window_ends_at and paid_online true

  Scenario: Order receipt: Unconfirmed shipped order completes after the window
    Given a seller "sa" with a listing "L" priced 600000
    And a buyer "b1"
    And "b1" has a shipped order for "L"
    When the auto-complete window passes without a confirm
    Then the order reads Completed with completed_at set and no auto_complete_at
    And exactly one OrderCompleted is published for the order with completed_by SYSTEM

  Scenario: Order receipt: Return on a shipped order is accepted and announced
    Given a seller "sa" with a listing "L" priced 600000
    And a buyer "b1"
    And "b1" has a shipped order for "L"
    When "b1" requests a return of 200000 on the order
    Then the call succeeds
    And the return reads PENDING for "b1"
    And exactly one ReturnRequested is published for the order with the buyer, the seller and refund_amount 200000
