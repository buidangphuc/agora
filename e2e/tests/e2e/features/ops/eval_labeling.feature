@ops @admin @evalLabelingUi
Feature: Blind labelling in the admin app (eval-admin-labeling-ui)
  The scenario empties the eval tables, seeds traces in Langfuse and needs short worker intervals on eval, so it
  belongs to the operations suite. The forbidden-words check matches eval, judge, guard, synthetic, arm, model, gold and
  control as whole words, case-insensitively, in visible page text only.

  @overlay_eval_labeling @needs_langfuse
  Scenario: Labeling UI: A labeler works through the queue in the browser
    Given a labeler with a permanent password
    And a synthetic labelling batch with tasks for that labeler
    And the labeler signs in on the admin login page
    When the labeler opens the labelling screen
    Then the labelling screen shows one task with a question, an answer and no forbidden words
    And no card on the labelling screen is a link
    When the labeler marks the task "Đạt" and submits
    Then the labelling screen shows a different task
    And the labelling screen still has no forbidden words
    And no response of the session exposed a verdict, source, arm or model field
    And the batch report counts one finished ordinary task
