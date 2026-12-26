@admin @evalLabelingUi
Feature: Blind labelling and labeler accounts in the admin app (eval-admin-labeling-ui)
  Scenario names echo openspec/changes/eval-admin-labeling-ui. Every refusal is paired with a positive
  control so it cannot pass vacuously. The forbidden-words check matches eval, judge, guard, synthetic,
  arm, model, gold and control as whole words, case-insensitively, in visible page text only.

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
