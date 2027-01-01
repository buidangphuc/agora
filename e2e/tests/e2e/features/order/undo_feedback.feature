@order @seller @buyer @notification
Feature: One refund reads the same for both parties, online and in cash
  Each party reads in the own app the card that order computed. (change feedback-in-apps)

  Scenario: Undo feedback: One refund reads the same online and in cash
    Given "b1" has two delivered orders of one listing, one paid online and one in cash
    When "b1" asks to return 100000 of each
    And the seller approves both returns
    Then the buyer and the seller read both returns as approved with the same amounts
    When the seller refunds both, pays the cash and "b1" confirms it
    Then the buyer and the seller read the online return as arrived and the cash return as done

  Scenario: Undo feedback: A rejected return is told with its reason and its deadline
    Given "b1" has asked to return a part of a delivered order
    When the seller rejects the return with "hàng đã qua sử dụng"
    And "b1" follows the notice of the rejection in the inbox
    Then the notice and the page it opens name the reason and the same last day to complain
    And the page offers "Khiếu nại lên Agora"
