@buyer @legal_reacceptance @legal_consent
Feature: Users with stale acceptance are asked to accept again (change frontend-legal-pages)
  A signed-in user whose latest TERMS or PRIVACY_POLICY record is absent or differs from the current
  configured version sees a blocking dialog on every non-legal route. Legacy users are seeded through
  real Register calls, then their consent rows are removed. A user "at a newer or older version"
  is seeded by registering under the changed-versions identity stack.

  Scenario: A legacy user is prompted and accepts
    Given a legacy user without TERMS or PRIVACY_POLICY consent rows is signed in
    When the user loads the home page
    Then the re-acceptance dialog with "Đồng ý" and "Đăng xuất" is visible
    When the user clicks "Đồng ý" in the re-acceptance dialog
    Then the gateway received 1 RecordConsent call
    And the re-acceptance dialog closes within 1 second
    And the ledger holds TERMS and PRIVACY_POLICY records at the current versions with source "account"
    When the user reloads the page
    Then no re-acceptance dialog shows
