@tracking @buyer
Feature: GA4 / GTM data layer pattern
  As the platform, a rendered product list pushes GA4 ecommerce items to
  window.dataLayer and sends its tracking beacons to the edge as one batched
  request, fanned out per item under a shared event group id, loading
  GTM when a container id is configured and without personal data.

  @needsBuyer @needsListing
  Scenario: dataLayer receives ecommerce items
    Given a buyer is logged in
    And a listing has been seeded via the API
    When the buyer opens the home page while recording tracking beacons
    Then window.dataLayer contains a "view_item_list" entry with ecommerce items
    And that dataLayer entry is immediately preceded by an ecommerce null reset
