@buyer @account_privacy_ui
Feature: Account privacy page (change frontend-account-privacy)
  A signed-in user changes their consent with a server record and requests account deletion from
  /account/privacy. Real PrivacyService RPCs through the gateway; nothing is mocked.

  Scenario: PV5 Saving a change records one row per changed purpose
    Given a signed-in privacy buyer with analytics granted and the consent cookie "a=1&m=0&p=0"
    When the buyer opens the privacy page
    And the buyer switches "Phân tích" off and "Tiếp thị" on and saves
    Then the toast "Đã lưu lựa chọn của bạn." is shown
    And the privacy consent cookie holds "a=0&m=1"
    And the gateway received 1 RecordConsent call from the privacy buyer
    And the ledger gained exactly 2 account rows for ANALYTICS withdrawn and MARKETING granted at version "1"
    And the consent history shows the 2 new records

  Scenario: PV16 Confirming with the password schedules deletion
    Given the privacy stack runs the default 48 hour cancel window
    And a signed-in privacy buyer with no obligations
    When the buyer opens the privacy page
    And the buyer opens the deletion dialog and confirms with the correct password
    Then the pending deletion panel shows with the "Hủy yêu cầu xóa" button
    And the stored erase time is the deletion window after the request within 5 seconds
