@analytics @order @seller @integration
Feature: Cancelled and refunded orders correct the seller's figures
  A paid order writes its lines to `order_facts`. A cancel or a refunded return appends compensating
  rows on the day of the sale, so revenue, units and the demand forecast count net sales.
  (order-facts-corrections / order-facts, demand-forecast-job)

  A day is a calendar day in Vietnam. (vietnam-business-day / order-facts)

  The revenue scenarios read GetRevenueBreakdown and GetSellerFunnel as the seller. The forecast scenario
  waits for the next export cycle (15 s in an env, 300 s on plain compose; override the wait with OFB_EXPORT_WAIT_S), then runs
  the real job image.

  Scenario: Net order facts: A cancelled order leaves the seller's revenue
    Given a new seller with a listing "L" priced 200000
    And "b1" pays an order of 1 unit of "L"
    And the seller's figures reach 200000 revenue, 1 unit and 1 order
    When "b2" pays an order of 3 units of "L"
    Then the seller's figures reach 800000 revenue, 4 units and 2 orders
    When "b2" cancels that order
    Then the seller's figures reach 200000 revenue, 1 unit and 1 order

  Scenario: Net order facts: A partial return lowers the revenue and keeps the units
    Given a new seller with a listing "L" priced 300000
    And "b1" pays an order of 2 units of "L"
    And the seller's figures reach 600000 revenue, 2 units and 1 order
    When a return of 240000 of that order is refunded
    Then the seller's figures reach 360000 revenue, 2 units and 1 order

  Scenario: Net order facts: A sale stands under today's date in Vietnam
    Given a new seller with a listing "L" priced 200000
    And "b1" pays an order of 1 unit of "L"
    And the seller's figures reach 200000 revenue, 1 unit and 1 order
    When the seller opens the revenue by day of the last 7 days
    Then the revenue table has one row, the Vietnam date of the sale, with 200000 revenue and 1 order

  Scenario: The forecast counts net units
    Given a new seller with a listing "L" priced 200000
    And the seller has another listing "GONE" priced 200000
    And "b1" pays an order of 3 units of "L"
    And "b2" pays an order of 2 units of "L"
    And "b2" cancels that order
    And "b3" pays an order of 1 unit of "GONE"
    And "b3" cancels that order
    When the export holds the sales and their corrections and the forecast job runs for the next day
    Then the median forecast of "L" is 3 units a day
    And "GONE" has no forecast
