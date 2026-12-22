@buyer @search
Feature: Search page rating filter
  As a buyer
  I want to narrow the search results to well-rated listings
  So that I can find products other buyers were happy with

  Scenario: Choosing a rating filters the results by URL
    Given published listings "A", "B", "C" and "D" matching one keyword with rating_avg 4.5, 3.5, 2 and no review
    When a buyer opens the search results for the rating keyword
    And the buyer selects "Từ 4 sao" in the rating group
    Then the URL contains minRating=4 and the results list only "A"
    And "Từ 4 sao" is marked selected
    And opening the same URL in a new tab shows the same results and selection
