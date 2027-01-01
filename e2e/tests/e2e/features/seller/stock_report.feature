@seller @analytics
Feature: The seller sees on the analysis page what is sold out
  A checkout lowers the stock in `listing`, `listing.events` carries it to the warehouse, and the card
  "Tồn kho" shows it to the seller.
  (seller-stock-report / seller-stock-report)

  Scenario: Stock report: A product that sells out appears on the card
    Given a new seller with a published listing of stock 1 and one of stock 9
    When a buyer checks out the only unit of the first listing
    And the seller opens the analysis page once the report counts it
    Then the stock card lists the first listing before the other, with stock 0 and a time since it is sold out
