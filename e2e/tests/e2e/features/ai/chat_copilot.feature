@seller @needsSeller @ai
Feature: Seller chat copilot
  As a seller, AI copilot suggests draft replies to buyer messages.

  Scenario: Seller uses chat copilot to generate reply drafts
    Given a seller is in a buyer conversation
    When the seller invokes the copilot
    Then a suggested reply is drafted

  Scenario: Copilot does not claim stock for an out-of-stock listing
    Given the seller has a published listing with stock 0
    When the seller asks the copilot "còn hàng không?" about the listing
    Then no draft claims the item is available and at least one draft says it is out of stock
