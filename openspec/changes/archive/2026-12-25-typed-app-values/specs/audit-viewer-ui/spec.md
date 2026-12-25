## MODIFIED Requirements

### Requirement: Filters live in the URL and map to QueryAuditLog

The page SHALL read `target_type`, `target_id`, `actor_id`, `action`, `from` and `to` from the URL query string, trim them, ignore empty values, cap `target_id` and `actor_id` at 128 characters and `cursor` at 256, refuse a `target_type` or `action` outside the audit catalogue, and send only the non-empty ones as `targetType`, `targetId`, `actorId`, `action`, `createdAfter`, `createdBefore`. `from` and `to` SHALL be `YYYY-MM-DD` days in UTC+07:00, both inclusive: `createdAfter` is `from` 00:00 +07:00 and `createdBefore` is the day after `to` at 00:00 +07:00. The filter form SHALL be a GET form pre-filled from the URL, with a "Lọc" button and a "Xóa bộ lọc" link to `/admin/audit`.

#### Scenario: All filters are forwarded
- **WHEN** the URL is `?target_type=order&target_id=o-1&actor_id=a-1&action=order.force_fail&from=2026-10-01&to=2026-10-02`
- **THEN** the request has targetType "order", targetId "o-1", actorId "a-1", action "order.force_fail", createdAfter 2026-09-30T17:00:00Z and createdBefore 2026-10-02T17:00:00Z
- **VERIFIED BY**: `apps/admin/src/features/admin/domain/auditFilters.test.ts` `maps url params to request filters`

#### Scenario: Empty and whitespace filters are omitted
- **WHEN** the URL is `?target_id=%20%20&action=`
- **THEN** the request carries no targetId, no action and no time bound
- **VERIFIED BY**: `apps/admin/src/features/admin/domain/auditFilters.test.ts` `omits blank values`

#### Scenario: Same day range is valid and inclusive
- **WHEN** `from` and `to` are both `2026-10-05`
- **THEN** createdAfter is 2026-10-04T17:00:00Z and createdBefore is 2026-10-05T17:00:00Z
- **VERIFIED BY**: `apps/admin/src/features/admin/domain/auditFilters.test.ts` `same day is inclusive`

#### Scenario: Oversized value is capped
- **WHEN** `actor_id` is 500 characters long and `cursor` is 600 characters long
- **THEN** the request actorId is its first 128 characters and the cursor is its first 256 characters
- **VERIFIED BY**: `apps/admin/src/features/admin/domain/auditFilters.test.ts` `caps long values`

#### Scenario: Only a start date is given
- **WHEN** the URL is `?from=2026-10-01` with no `to`
- **THEN** createdAfter is 2026-09-30T17:00:00Z and the request carries no createdBefore
- **VERIFIED BY**: `apps/admin/src/features/admin/domain/auditFilters.test.ts` `from only sets a lower bound`

#### Scenario: Only an end date is given
- **WHEN** the URL is `?to=2026-10-02` with no `from`
- **THEN** createdBefore is 2026-10-02T17:00:00Z and the request carries no createdAfter
- **VERIFIED BY**: `apps/admin/src/features/admin/domain/auditFilters.test.ts` `to only sets an upper bound`

#### Scenario: Unparseable date is refused locally
- **WHEN** `from` is `2026-13-45` or `abc`
- **THEN** the page shows "Ngày không hợp lệ. Vui lòng chọn lại." and `QueryAuditLog` is called zero times
- **VERIFIED BY**: `apps/admin/src/app/admin/audit/page.test.tsx` `shows a local error for a bad date`

#### Scenario: Form is pre-filled from the URL
- **WHEN** the page renders with `?actor_id=a-1&from=2026-10-01`
- **THEN** the "Người thực hiện (ID)" input has value "a-1", the "Từ ngày" input has value "2026-10-01", and the form method is GET
- **VERIFIED BY**: `apps/admin/src/features/admin/AuditLogView.test.tsx` `prefills filters from the url`

#### Scenario: Filtering by target narrows the list
- **WHEN** an admin has seeded events for two different order ids and opens `/admin/audit?target_type=order&target_id=<first id>`
- **THEN** every row shows the first order id and no row shows the second
- **VERIFIED BY**: `apps/admin/src/features/admin/domain/auditFilters.test.ts` `maps url params to request filters`; `contexts/audit/audit/internal/store/store_test.go` `TestRepositoryFilterParity`

#### Scenario: Filtering by action and actor
- **WHEN** an admin seeds events with a per-run unique actor id with actions "kyc.review" and "order.force_fail" and submits the form with the action "kyc.review" and the actor id of the seeded actor
- **THEN** only rows with action "kyc.review" and that actor are listed
- **VERIFIED BY**: `apps/admin/src/features/admin/domain/auditFilters.test.ts` `maps url params to request filters`; `contexts/audit/audit/internal/store/store_test.go` `TestRepositoryFilterParity`

#### Scenario: Day edge in Vietnam time
- **WHEN** an admin has events at 2026-10-05T16:59:59Z and 2026-10-05T17:00:00Z for one target and filters with `from` and `to` both 2026-10-05
- **THEN** the list shows the 16:59:59Z event and does not show the 17:00:00Z event
- **VERIFIED BY**: `apps/admin/src/features/admin/domain/auditFilters.test.ts` `same day is inclusive`; `contexts/audit/audit/internal/audit/audit_test.go` `TestQueryTimeRangeBoundaries`

#### Scenario: Date range excludes events outside it
- **WHEN** an admin filters with `from` and `to` both set to a day with no seeded events
- **THEN** the page shows "Không có sự kiện nào"
- **VERIFIED BY**: `apps/admin/src/app/admin/audit/page.test.tsx` `shows the empty state when no events match`; `contexts/audit/audit/internal/audit/audit_test.go` `TestQueryTimeRangeBoundaries`

#### Scenario: Filters never reach the gateway for a non-admin
- **WHEN** a signed-in buyer opens `/admin/audit?actor_id=a-1`
- **THEN** the page renders the 403 result and `QueryAuditLog` is called zero times
- **VERIFIED BY**: `apps/admin/src/app/admin/audit/page.test.tsx` `does not query for a non-admin with filters`

#### Scenario: A name outside the catalogue is refused
- **WHEN** the URL is `?target_type=Listing` or `?action=Review.hide`
- **THEN** the page says "Loại đối tượng hoặc hành động không có trong danh mục." and does not call `QueryAuditLog`
- **VERIFIED BY**: `apps/admin/src/features/admin/domain/auditFilters.test.ts` `refuses %j, which is not in the catalogue`, `apps/admin/src/features/admin/AuditLogView.test.tsx` `says that a filter is not in the catalogue`
