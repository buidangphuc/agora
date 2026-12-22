@search @buyer
Feature: Search best-selling sort, minimum rating and projected sales and ratings
  As a buyer
  I want to sort by units sold and filter by rating
  So that I find popular and well-reviewed listings

  Scenario: A sales event sets the sold count within 30 seconds
    Given a published listing "L" that is indexed
    And a published listing "U" with rating_avg 3.5 and review_count 2
    When a ListingSalesChanged for "L" with sold_count 5 and changed_at T1 is published to order.events
    Then within 30 seconds the hit of "L" carries sold_count 5
    When a ListingRatingChanged for "L" with average_rating 4.5, review_count 2 and changed_at T1 is published to engagement.events
    Then within 30 seconds the hit of "L" carries rating_avg 4.5 and review_count 2
    When a buyer calls SearchListings for the keyword with min_rating 4, then with min_rating 3
    Then the first response returns only L and the second returns only L, U

  Scenario: Best-selling lists the highest sold count first
    Given published listings "A", "B" and "C" matching one keyword with sold counts 7, 0 and 3
    When a buyer calls SearchListings for the keyword with SORT_BY_BEST_SELLING
    Then the hits are A, C, B in that order
