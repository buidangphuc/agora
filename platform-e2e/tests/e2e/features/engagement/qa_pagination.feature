@engagement
Feature: Questions of a listing page forward through every row
  ListQuestionsByListing reads page.cursor as a decimal row offset and returns next_cursor, so no
  question is unreachable after the first page. Everything runs through the gateway.
  (change engagement-side-integrity)

  Scenario: Engagement SDK: Questions page forward through every row
    Given a seller "S" with a listing "L"
    And a buyer "B" who asked 250 questions on "L"
    When the questions of "L" are listed with page size 100 following the returned cursor
    Then the 3 pages hold 100, 100 and 50 questions with no row repeated or missing
    And the first two pages carry next cursors "100" and "200" and the third carries none
    And every page reports a total of 250
