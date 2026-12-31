## ADDED Requirements

### Requirement: The tracking report answers with enums

The tracking quality report SHALL give its verdict as `health`, its reasons as `issues` in the order of their words, and the type of
each row as `tracked_type`. A stored type outside the enum SHALL be `EVENT_TYPE_UNSPECIFIED` with its text kept.

#### Scenario: Typed codes: The report names health, issues and types
- **WHEN** an admin reads the report
- **THEN** `health`, `issues` and `tracked_type` say what the deprecated text says
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/typed_report_test.go` `TestTrackingQualityReportAnswersWithEnums`

#### Scenario: Typed codes: A missing import keeps the health OK
- **WHEN** no GA4 import ran and nothing else is wrong
- **THEN** `issues` holds `TRACKING_ISSUE_GA4_MISSING` and `health` is `TRACKING_HEALTH_OK`
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/typed_report_test.go` `TestReconciliationIssuesAreEnumsAndAMissingImportKeepsHealthOK`
