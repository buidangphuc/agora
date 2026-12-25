@seller @needsSeller @ai
Feature: Seller chat copilot
  As a seller, AI copilot suggests draft replies to buyer messages.

  Scenario: Copilot does not claim stock for an out-of-stock listing
    Given the seller has a published listing with stock 0
    When the seller asks the copilot "còn hàng không?" about the listing
    Then no draft claims the item is available and at least one draft says it is out of stock
