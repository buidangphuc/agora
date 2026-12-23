@eval @overlay_eval_labeling @needs_langfuse @eval_labeling
Feature: A label records one verdict per task

  Background:
    Given 10 synthetic traces for feature "price" scenario "one_match" are snapshotted
    And "admin-root" creates batch "b1" with size=10 audience=SYNTHETIC

  Scenario: EB-12 Submit counts the label (Submit counts the label)
    When "labeler-1" calls NextTask
    And "labeler-1" submits FAIL for the current task with critique "wrong price" and edited answer "the price is 100000"
    Then the call succeeds
    And the submit response is empty
    And the batch report of "b1" shows ordinary_done 1 and controls_done 0
    When "labeler-1" calls NextTask
    Then the new task differs from the answered one
