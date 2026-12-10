@eval @eval_labeling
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

  Scenario Outline: EB-13 Unspecified verdict or oversize text is rejected (Invalid submissions are rejected)
    When "labeler-1" calls NextTask
    And "labeler-1" submits the invalid case "<case>" for the current task
    Then the call fails with INVALID_ARGUMENT
    And no label is stored
    When "labeler-1" calls NextTask again
    Then the unanswered task is served again

    Examples:
      | case             |
      | unspecified      |
      | fail_no_critique |
      | critique_2001    |
      | edited_8001      |

  Scenario: EB-14 Boundary text sizes are accepted in code points (Boundary text sizes are accepted)
    When "labeler-1" calls NextTask
    And "labeler-1" submits FAIL with a critique of 2000 and an edited answer of 8000 three-byte characters
    Then the call succeeds
    When "labeler-1" calls NextTask
    And "labeler-1" submits PASS for the current task
    Then the call succeeds
    And the stored FAIL label has a critique of 2000 and an edited answer of 8000 code points

  Scenario: EB-15 A second submit for the same task is rejected (Second submit is rejected)
    When "labeler-1" calls NextTask
    And "labeler-1" submits FAIL for the current task with critique "first critique" and edited answer ""
    And "labeler-1" submits FAIL again for the same task with critique "second critique" and edited answer ""
    Then the call fails with ALREADY_EXISTS
    And exactly one label is stored and its critique is "first critique"

  Scenario: EB-16 Another labeller's task is not found (Another labeller's task is not found)
    When "labeler-1" calls NextTask
    And "labeler-2" submits PASS for the task of "labeler-1"
    Then the call fails with NOT_FOUND
    And no label is stored

  Scenario: EB-19 SubmitLabel needs eval.label (SubmitLabel requires eval.label)
    When "labeler-1" calls NextTask
    And "buyer-1" submits PASS for the task of "labeler-1"
    Then the call fails with PERMISSION_DENIED
    When "nobody" submits PASS for the task of "labeler-1"
    Then the call fails with UNAUTHENTICATED
    And no label is stored
