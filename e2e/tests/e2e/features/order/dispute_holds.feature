@order @engagement
Feature: An open dispute holds the money and its end moves it
  Orders, returns and disputes are made through the gateway by real, distinct users; the apps are
  used where a person reads or decides. (change disputes-in-apps)

  Scenario: Disputes: A rejected return is disputed and a part is awarded
    Given an order of 500000 paid online whose return of 200000 the seller rejected
    When the buyer disputes the return in the browser
    Then both parties read the dispute before the ruling and the seller has one notice 130
    When a member of staff finds the dispute in the queue "Đang khiếu nại", investigates and awards 120000
    Then both cards name 200.000đ asked and 120.000đ awarded by the ruling
    And the buyer has one notice 131, the seller one 132, and neither has 106 or 107

  Scenario: Disputes: A ruling on reported cash holds the wallet until the buyer confirms
    Given a seller with a credited online sale
    And a cash return of 100000 that the seller decided and reported as paid
    When the buyer disputes it through the API
    Then while the dispute is open the seller card never says the order money is held
    When staff rule for the buyer with the whole limit
    Then the refund is owed by the ruling and the wallet holds its cash
    And the wallet page names the held cash and the seller card never says the order money is held
    And the notices 133 and 134 exist once
    When the buyer confirms the cash through the API
    Then no cash is held for a ruling and the wallet page has no line

  Scenario: Disputes: A lost dispute ends the cash and cannot be repeated
    Given a cash return of 100000 that the seller decided and reported as paid
    When the buyer disputes it through the API and staff rule for the seller
    Then the refund is done and the notices 135 and 136 exist once
    And a second dispute of the return fails with "failed_precondition"

  Scenario: Disputes: An open dispute stops both account deletions
    Given a completed cash order whose rejected return the buyer disputes
    When the buyer and the seller ask for the deletion of their accounts
    Then both are refused for open returns and for nothing else
    When staff reject the dispute
    Then the return is rejected again and the deletion of the buyer is accepted

  Scenario: Disputes: A dispute needs a return
    Given an order of 500000 paid online whose return of 200000 the seller rejected
    When the buyer opens a dispute of the order without naming the return
    Then the call fails with "invalid_argument" and the return still allows a dispute
