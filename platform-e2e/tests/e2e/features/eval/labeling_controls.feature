@eval @eval_labeling
Feature: Hidden controls are mixed into each labeller queue
  Gold items live in feature "general" so that the ordinary draw of a batch restricted to "price" never consumes them.

  Scenario: EC-01 Ratios are honoured (Control ratios are honoured)
    Given 120 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And 30 gold traces with expected verdict "fail" for feature "general" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=100 audience=SYNTHETIC features=price gold=0.1 repeat=0.1 double=0.1
    When "labeler-1" drains every task of the queue as "q"
    Then the first task of the drained queue "q" reported remaining 130
    And the batch report of "b1" shows ordinary_done 100 and controls_done 30

  Scenario: EC-04 A missing gold pool shrinks controls and is reported (Gold shortage is reported)
    Given 100 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And 4 gold traces with expected verdict "fail" for feature "general" scenario "one_match" are snapshotted
    And 20 synthetic traces for feature "general" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=100 audience=SYNTHETIC features=price gold=0.1
    When "labeler-1" drains every task of the queue as "q"
    Then the drained queue "q" served 4 gold tasks
    And the batch report of "b1" shows shortfall_gold 6

  Scenario: EC-05 A double item reaches two different labellers (Double items reach two labellers)
    Given 60 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=50 audience=SYNTHETIC features=price double=0.2
    When "labeler-1" drains every task of the queue as "first"
    And "labeler-2" drains every task of the queue as "second"
    Then the drained queue "first" holds 60 distinct items
    And the drained queue "second" holds 60 distinct items
    And the drained queues "first" and "second" hold the same items in a different order
    And the batch report of "b1" shows size 50
    And the batch report of "b1" shows shortfall_double 0

  Scenario: EC-19 A single labeller reports the double shortfall (Single labeller double shortfall is reported)
    Given 60 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=50 audience=SYNTHETIC features=price double=0.2
    When "labeler-1" drains every task of the queue as "q"
    Then the drained queue "q" holds 60 distinct items
    And the batch report of "b1" shows shortfall_double 10
