@admin @evalLabelingUi
Feature: Blind labelling and labeler accounts in the admin app (eval-admin-labeling-ui)
  Scenario names echo openspec/changes/eval-admin-labeling-ui. Every refusal is paired with a positive
  control so it cannot pass vacuously. The forbidden-words check matches eval, judge, guard, synthetic,
  arm, model, gold and control as whole words, case-insensitively, in visible page text only.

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
    And the batch report counts one more finished ordinary task

  Scenario: Eval admin UI: An admin creates a labeler who can sign in
    Given an admin is logged in
    When the admin creates a labeler through the labelers page
    Then the labelers page shows the username, a one-time password of 22 characters and a copy button
    And the one-time password is absent from the URL, cookies, localStorage and sessionStorage
    When the admin reloads the labelers page
    Then the one-time password is absent from the URL, cookies, localStorage, sessionStorage and page text
    When the admin opens the admin page "/admin/eval/batches"
    And the admin opens the admin page "/admin/eval/labelers"
    Then the one-time password is absent from the URL, cookies, localStorage, sessionStorage and page text
    And the account exists and its first login requires a password change
    When the new labeler signs in on the admin login page with the one-time password
    Then the browser lands on "/change-password"
    When the labeler opens the admin page "/label"
    Then the browser lands on "/change-password"
    When the labeler sets a new password "Fresh-pass-77"
    Then the browser lands on "/label"
    And the labeler can sign in through the gateway with "Fresh-pass-77" without a forced change
    And the one-time password no longer signs in
