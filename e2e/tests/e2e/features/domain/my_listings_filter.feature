@seller
Feature: ListMyListings filters the caller's own listings by status and title
  ListingService.ListMyListings returns only the caller's own listings, optionally narrowed by a set of
  statuses (OR) and a case-insensitive title substring (AND with the statuses). Pages stay id-ordered and
  cursor-paged, page.total counts the filtered set, and the query text is never logged.
  (domain-my-listings-filter)

  Scenario: A single status returns only that status
    Given a seller owns 3 published, 2 draft and 1 rejected listings
    When the seller lists their listings with statuses "PUBLISHED"
    Then the response holds exactly the published listings and page total is 3
