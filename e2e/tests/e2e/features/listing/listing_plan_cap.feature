@seller @plan_cap
Feature: Seller plan caps the number of listings
  The seller's plan max_listings limits CreateListing through the gateway. The rejection
  carries the stable reason PLAN_LISTING_LIMIT. Existing listings are never removed or hidden.

  Scenario: FREE seller is blocked at the 11th listing end to end
    Given a plan-cap seller on the plan "plan_free" who owns 10 listings of mixed statuses
    When the plan-cap seller creates another listing
    Then the create is rejected as RESOURCE_EXHAUSTED with reason "PLAN_LISTING_LIMIT"
    And the plan-cap seller's listing list has 10 entries
    When the plan-cap seller deletes one listing and creates another
    Then the plan-cap seller's create succeeds
