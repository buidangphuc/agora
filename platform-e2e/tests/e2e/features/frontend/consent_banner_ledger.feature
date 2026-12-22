@buyer @consent_banner_ledger @freshVisitor
Feature: Vietnamese consent banner that records signed-in choices (change frontend-legal-pages)
  The banner keeps the cookie behaviour of the consent capability; a signed-in commit also writes
  the changed purposes to the consent ledger, an anonymous one never calls PrivacyService.

  Scenario: Signed-in save records only changed purposes
    Given a user registered at the current versions is signed in with the consent cookie "a=1&m=0&p=0"
    When the user opens the banner from "Cài đặt cookie", turns on "Cá nhân hóa" and clicks "Lưu lựa chọn"
    Then the consent cookie holds "a=1&m=0&p=1"
    And the gateway received 1 RecordConsent call
    And the newest ledger row is PERSONALIZATION granted with source "banner" and version "1"
    And the ledger gained exactly 1 row after the Register rows
