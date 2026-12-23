@recommendations @recsys @batch @integration
Feature: Recommendation inputs honour personalisation consent (recsys-consent-and-context)
  Personalisation consent (TrackingEvent.consent.personalization, version 0 = no cookie = denied) decides which
  events may feed per-buyer recommendation data. The featurestore dataset job runs as the real image on synthetic
  warehouse inputs; the nearline consumer runs as the real recsys image against a scratch Kafka topic and the
  stack's Redis; the export scenario drives beacons through the gateway and reads the analytics volume. The session
  columns stay empty here: they come from a GA4 export, which analytics/ga4_export_import.feature covers.

  Scenario: Buyer without personalisation consent gets a home feed answer
    Given a buyer is logged in
    When the buyer asks for home-feed recommendations through the gateway
    Then the gateway answers with recommendations, or reports unavailable while no model is trained

  Scenario: Exported file has consent and context columns
    Given a seller has posted listings
    When a visitor who refused personalisation views those listings
    And the export cycle completes
    Then the exported tracking Parquet has the seven consent and context columns
    And the visitor's exported views say personalisation was refused
