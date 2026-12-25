@search @buyer
Feature: Search and suggestions match without accents
  Vietnamese buyers often type without accents. The index keeps a folded form of the title and the
  description beside the written one. (spec search-query-correctness)

  Scenario: A buyer who types without accents finds an accented listing
    Given a published listing whose title has Vietnamese accents is indexed
    When the buyer types that title without accents in the search bar
    Then the search bar suggests the accented title
    When the buyer submits the search
    Then the search page shows that listing
