## ADDED Requirements

### Requirement: An AI report row names its surface

A row of the AI surface report SHALL carry `ai_surface`. A stored surface outside the enum SHALL be `AI_SURFACE_UNSPECIFIED` with its
text kept.

#### Scenario: Typed codes: A surface of the report is typed
- **WHEN** an admin reads the AI surface report
- **THEN** each known surface has its enum value and every row keeps its text
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/typed_report_test.go` `TestAiSurfaceReportNamesTheSurface`

#### Scenario: Typed codes: A surface that is not in the enum stays unspecified
- **WHEN** a stored surface is not a value of the enum
- **THEN** `ai_surface` is `AI_SURFACE_UNSPECIFIED` and `surface` keeps the text
- **VERIFIED BY**: `contexts/analytics/analytics/internal/rpc/typed_report_test.go` `TestAiSurfaceReportNamesTheSurface`
