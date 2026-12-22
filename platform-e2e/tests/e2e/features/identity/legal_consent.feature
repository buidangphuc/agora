@auth @buyer @legal_consent
Feature: Legal versions at registration and the consent ledger
  Register requires the current Terms and Privacy versions and stores them as consent rows;
  PrivacyService records and lists each user's own consent decisions (change identity-legal-consent).

  @destructive
  Scenario: Boot fails without a configured version
    When the team-identity image is started with PRIVACY_POLICY_VERSIONS empty
    Then the identity process exits non-zero and its log names PRIVACY_POLICY_VERSIONS

  Scenario: Banner choice stores one row per changed purpose
    Given a signed-in buyer who registered with the current versions
    Then Register succeeds and ListMyConsents for the new user returns exactly the TERMS and PRIVACY_POLICY records at the current versions
    When the buyer records ANALYTICS granted and MARKETING denied from the banner
    Then RecordConsent succeeds and exactly 2 banner records were added for ANALYTICS and MARKETING
