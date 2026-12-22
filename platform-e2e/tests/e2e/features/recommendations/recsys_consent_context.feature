@recommendations @recsys @batch @integration
Feature: Recommendation inputs honour personalisation consent (recsys-consent-and-context)
  Personalisation consent (TrackingEvent.consent.personalization, version 0 = no cookie = denied) decides which
  events may feed per-buyer recommendation data. The featurestore dataset job runs as the real image on synthetic
  warehouse inputs; the nearline consumer runs as the real recsys image against a scratch Kafka topic and the
  stack's Redis; the export scenario drives beacons through the gateway and reads the analytics volume. Needs the
  rebuilt platform-featurestore, platform-recsys and team-analytics images.

  Scenario: Denied buyer is served popular recommendations
    Given a buyer is logged in
    When the signed-in buyer with no granted events calls Recommend for the home feed through the gateway
    Then the Recommend response lists at least 1 listing id

  Scenario: Exported file has consent and context columns
    Given a GA4 export for today with a "spring" session and a "summer" session for two visitors
    And the ga4import job has run for the fixture date
    When one visitor posts 4 views and the other visitor posts 2 views, each with their GA client id
    And the export cycle completes
    Then the exported tracking Parquet has the seven consent and context columns
    And the spring visitor's exported rows carry the spring session source, medium and campaign and consent personalization false with version 1
