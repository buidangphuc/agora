@auth @data_export
Feature: A signed-in user exports the data team-identity holds about them
  PrivacyService.ExportMyData returns one bounded JSON document for the caller only, without
  credentials, never cacheable (change identity-data-export).

  Scenario: Export lists every identity-held record of the caller
    Given an export buyer "A" with 2 addresses, 3 sessions, 5 login events and 4 consent records
    When "A" exports their data through the gateway
    Then the export is OK and holds 2 addresses, 3 sessions, 5 login events and 4 consents
    And the export account user id is the id of "A"
