## MODIFIED Requirements

### Requirement: Admin report RPCs
`AnalyticsQueryService` SHALL add `rpc GetRetentionCohorts(GetRetentionCohortsRequest) returns (GetRetentionCohortsResponse)`, `rpc GetExperimentReadout(GetExperimentReadoutRequest) returns (GetExperimentReadoutResponse)` and `rpc GetAiSurfaceReport(GetAiSurfaceReportRequest) returns (GetAiSurfaceReportResponse)`. Each rpc comment SHALL state admin-only (permission `insight.view`) and that the output is aggregate counts with no ids. The messages SHALL have the fields and numbers listed in the initiative spec: `GetRetentionCohortsRequest {from=1 Timestamp, weeks=2 uint32}`, `RetentionCohort {cohort_week=1 string, cohort_size=2 int64, d1=3, d7=4, d30=5 double, weekly_active=6 repeated double, repeat_purchase_30d=7 double}`, `GetRetentionCohortsResponse {cohorts=1 repeated}`, `GetExperimentReadoutRequest {flag=1 string, from=2, to=3 Timestamp}`, `ExperimentVariantRow {variant=1 string, exposed=2 int64, converted=3 int64, rate=4, ci_low=5, ci_high=6 double}`, `GetExperimentReadoutResponse {variants=1 repeated, window_days=2 uint32}`, `GetAiSurfaceReportRequest {from=1, to=2 Timestamp}`, `AiSurfaceRow {surface=1, model_version=2 string, shown=3, accepted=4, edited=5, dismissed=6 int64, ai_surface=7 AiSurface}`, `GetAiSurfaceReportResponse {rows=1 repeated}`.

#### Scenario: Three RPCs present with their message types
- **WHEN** the descriptor of `AnalyticsQueryService` is inspected
- **THEN** it has `GetRetentionCohorts`, `GetExperimentReadout` and `GetAiSurfaceReport`, each from its request type to its response type, and no streaming
- **VERIFIED BY**: `contracts/platform/analytics/v1/aidata_compat_test.go` "TestAiData_ReportRpcsShape"

#### Scenario: Message fields sit at the specified numbers
- **WHEN** the descriptors of the nine new messages are inspected
- **THEN** every field has the name, number, type and repeated flag listed in this requirement
- **VERIFIED BY**: `contracts/platform/analytics/v1/aidata_compat_test.go` "TestAiData_ReportMessagesShape"

#### Scenario: Existing query surface is untouched
- **WHEN** the earlier `AnalyticsQueryService` rpcs and messages are compared with the baseline pinned in the test
- **THEN** every earlier rpc, message, field name, number and type is identical, including `GetRecommendationPerformance` and `GetSearchPerformance`
- **VERIFIED BY**: `contracts/platform/analytics/v1/aidata_compat_test.go` "TestAiData_ExistingQuerySurfaceUntouched"

#### Scenario: Admin-only and aggregate-only are documented
- **WHEN** the comments on the three rpcs are read
- **THEN** each contains `permission `insight.view`` and states that no ids or per-user data are returned
- **VERIFIED BY**: `contracts/platform/analytics/v1/aidata_compat_test.go` "TestAiData_ReportRpcsDocumentedAdminOnly"

#### Scenario: Window and interval semantics are documented
- **WHEN** the comments on `GetRetentionCohortsRequest.weeks`, `RetentionCohort`, `ExperimentVariantRow`, `GetExperimentReadoutResponse.window_days` and `DayRevenue.day` are read
- **THEN** they state weeks `1..26` with 0 meaning 12 and out of range as INVALID_ARGUMENT, the cohort week as a Monday in Vietnam, shares in 0..1, the 95% Wilson interval, the conversion window as a paid order within 7 days of the first exposure, and the revenue day as a date in Vietnam
- **VERIFIED BY**: `contracts/platform/analytics/v1/aidata_compat_test.go` "TestAiData_ReportSemanticsDocumented"

#### Scenario: Empty report is a valid response
- **WHEN** a response with zero cohorts, zero variants or zero rows is serialised and parsed
- **THEN** each parses to an empty list and no error, so the schema never forces a fabricated row
- **VERIFIED BY**: `contracts/platform/analytics/v1/aidata_compat_test.go` "TestAiData_EmptyReportsRoundTrip"

#### Scenario: Wire compatible both ways
- **WHEN** bytes of an `AnalyticsQueryService` message serialised by the previous schema are parsed with the new one, and a `GetDemandForecastResponse` with `generated_at` is parsed by the previous schema
- **THEN** both parses succeed and fields 1 to 7 are unchanged
- **VERIFIED BY**: `contracts/platform/analytics/v1/aidata_compat_test.go` "TestAiData_WireCompatible"

#### Scenario: The report messages carry no personal data
- **WHEN** the field names of the nine new messages are scanned
- **THEN** none is named `user_id`, `anonymous_id`, `session_id`, `email`, `phone` or `ip`
- **VERIFIED BY**: `contracts/platform/analytics/v1/aidata_compat_test.go` "TestAiData_ReportsCarryNoPersonalData"
