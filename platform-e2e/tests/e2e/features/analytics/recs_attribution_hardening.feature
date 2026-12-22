@recommendations @analytics @admin @integration
Feature: Recommendation attribution counts server truth and matches clicks to impressions
  GetRecommendationPerformance credits purchases from paid order lines (not purchase beacons), counts
  a click only on a listing its impression showed, keeps a reused impression id's placements and models
  apart, and leaves still-open attribution windows out of the conversion rate.
  (recs-attribution-hardening / recsys-online-evaluation)

  Each scenario posts beacons under its own test-only placement id and model version so its rows are
  isolated from other tests. The scenarios that need a purchase pay a real order through the gateway;
  the warehouse reads it from order facts once team-order's event has been consumed, so they poll.

  Scenario: A purchase after a recommended click is attributed
    When a logged-in buyer clicks a recommended listing and then pays an order for that listing
    Then the report row for that placement and model counts that purchase
