@chat
Feature: A chat thread shows the product it is about
  chat stores the title and the first picture that listing reports when the thread is created, and the
  buyer app shows them in the inbox.
  (change chat-thread-content)

  Scenario: A new thread shows the product's title and picture
    Given a seller "S" with a listing "L" that has a picture
    And a buyer "B"
    When "B" opens a thread naming "S" as seller on "L"
    Then the inbox of "B" shows the title and the picture of "L"
