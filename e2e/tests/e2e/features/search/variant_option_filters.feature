@search @buyer
Feature: Colour filters use the options the seller chose
  The seller picks the colour of a variant from a list. The words of a listing never give a colour.
  (spec variant-options)

  Scenario: A buyer finds a pink variant and not a lamp whose name sounds like colours
    Given a shirt with a pink variant and a lamp titled "Đèn bàn trang trí" are indexed under one keyword
    When the buyer opens the search results for that keyword
    Then the colour filter offers "Hồng" and neither black nor white
    When the buyer picks the colour "Hồng"
    Then only the shirt is listed and the lamp is not
