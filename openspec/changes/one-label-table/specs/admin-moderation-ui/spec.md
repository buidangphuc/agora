## MODIFIED Requirements

### Requirement: Admin acts on a report and closes it

A report row SHALL offer "Xử lý tin đăng" (the reject / ban dialog of the queue, applied to the reported listing through `ModerateListing`) and "Đóng báo cáo". The close dialog SHALL require an outcome (`ACTIONED` or `DISMISSED`) and a trimmed note of 1 to 500 characters, SHALL call `ResolveReport` once, SHALL block a second submit while pending, and SHALL revalidate `/admin/reports` so a closed report leaves the `OPEN` filter. Closing SHALL be independent of moderating: neither call implies the other.

#### Scenario: Moderation UI: Close a report as actioned
- **WHEN** a moderator closes a report with outcome "Đã xử lý" and the note "Đã khóa tin đăng"
- **THEN** one `ResolveReport` call with status ACTIONED and that note is sent, the toast "Đã đóng báo cáo." appears and the report leaves the OPEN list
- **VERIFIED BY**: `apps/admin/src/features/admin/reportActions.test.ts` `close sends one call and revalidates`

#### Scenario: Moderation UI: Close needs a note
- **WHEN** a moderator submits the close dialog with an empty or whitespace note
- **THEN** the submit is blocked, no call is made and the dialog shows "Vui lòng nhập ghi chú xử lý."
- **VERIFIED BY**: `apps/admin/src/features/admin/CloseReportDialog.test.tsx` `blocks an empty note`

#### Scenario: Moderation UI: Close note length boundary
- **WHEN** the note has 500 characters, and then 501 characters
- **THEN** the 500-character note is sent and the 501-character note is blocked locally with no gateway call
- **VERIFIED BY**: `apps/admin/src/features/admin/reportActions.test.ts` `validates note length 1 to 500`

#### Scenario: Moderation UI: Dismiss a report
- **WHEN** a moderator closes a report with outcome "Đã bác bỏ" and a note
- **THEN** one `ResolveReport` call with status DISMISSED is sent and the report appears under the "Đã bác bỏ" filter
- **VERIFIED BY**: `apps/admin/src/features/admin/reportActions.test.ts` `dismiss sends DISMISSED`

#### Scenario: Moderation UI: Close fails closed when audit is down
- **WHEN** `ResolveReport` answers `Unavailable`
- **THEN** the dialog shows the audit message and the report stays OPEN
- **VERIFIED BY**: `apps/admin/src/features/admin/reportActions.test.ts` `maps unavailable to the audit message`

#### Scenario: Moderation UI: Already-closed report
- **WHEN** `ResolveReport` answers `FailedPrecondition`
- **THEN** the dialog shows "Báo cáo này đã được xử lý." and the list is revalidated
- **VERIFIED BY**: `apps/admin/src/features/admin/reportActions.test.ts` `maps failed precondition`

#### Scenario: Moderation UI: A forged close by a non-admin is refused
- **WHEN** a non-admin session invokes the close server action and the gateway answers `PermissionDenied`
- **THEN** the action returns "Bạn không có quyền thực hiện thao tác này." and the report is unchanged
- **VERIFIED BY**: `apps/admin/src/features/admin/reportActions.test.ts` `maps permission denied`

#### Scenario: Moderation UI: Admin bans a reported listing and closes the report
- **WHEN** a buyer reports a published listing, a moderator opens `/admin/reports`, uses "Xử lý tin đăng" with decision "Khóa" and then closes the report as "Đã xử lý" with a note
- **THEN** the listing is NOT_FOUND for an anonymous visitor and the report is listed under "Đã xử lý" and no longer under "Đang mở"
- **VERIFIED BY**: `e2e/tests/e2e/features/frontend/admin_cases_ui.feature` `Moderation UI: Admin bans a reported listing and closes the report`

#### Scenario: Moderation UI: Admin dismisses a report
- **WHEN** a moderator closes an open report as "Đã bác bỏ" with a note
- **THEN** the report moves from "Đang mở" to "Đã bác bỏ" and the listing stays visible to an anonymous visitor
- **VERIFIED BY**: `apps/admin/src/features/admin/CloseReportDialog.test.tsx` `dismiss outcome is sent as dismissed (Moderation UI: Dismiss a report)`, `contexts/community/engagement/internal/rpc/reports_test.go` `TestResolveReportDismissed`

#### Scenario: Moderation UI: Closing a report fails closed when audit is down
- **WHEN** `audit` is stopped and a moderator closes a report in the browser
- **THEN** the dialog shows the audit message and the report is still OPEN after `audit` restarts
- **VERIFIED BY**: `contexts/community/engagement/internal/engagement/report_test.go` `TestResolveReportAuditFailureFailsClosed`; `contexts/community/engagement/internal/upstream/audit_test.go` `TestAuditWriterTimeoutIsBounded`; `apps/admin/src/features/admin/reportActions.test.ts` `maps unavailable to the audit message`; `apps/admin/src/features/admin/CloseReportDialog.test.tsx` `shows a failure and stays open (Moderation UI: Close fails closed when audit is down)`
