@buyer @order
Feature: Buyer orders UI - list, detail, timeline and return flow
  The rebuilt /account/orders and /account/orders/[id] screens (ui-phase-orders):
  status tabs and pagination held in the URL, the saga failure checkpoint, the
  return Modal with validation, the 403 page for another buyer's order and the
  375px layout. Needs the full local stack (gateway, order, payment, listing).

  @needsBuyer @needsListing
  Scenario: The return Modal validates and then submits
    Given I am logged in as a buyer via API
    And the buyer has a delivered order
    When I open the order detail page
    And I open the return Modal
    And I submit the return form without a reason
    Then the return form shows the reason error and stays open
    When I submit the return form with reason "defective"
    Then the return section shows the request as pending

  @needsBuyer @needsListing
  Scenario: An order of another user shows 403
    Given I am logged in as a buyer via API
    And an order belongs to a different buyer
    When I open the order detail page
    Then the 403 page is shown with a link back to my orders
    And no item of that order is rendered
    And no recipient, item or amount of that order appears in the page
