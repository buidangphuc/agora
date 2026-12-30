## MODIFIED Requirements

### Requirement: Listing moderation statuses and ModerationInfo

`ListingStatus` in `platform/listing/v1/listing.proto` SHALL gain `LISTING_STATUS_PENDING_REVIEW = 4`, `LISTING_STATUS_BANNED = 5` and `LISTING_STATUS_HELD = 6`; values 0-3 SHALL NOT change. `Listing` SHALL gain `ModerationInfo moderation = 12` with `ModerationInfo { reason_code = 1, note = 2, screen_flags = 3 (repeated string), decided_at = 4 (google.protobuf.Timestamp) }`. The text fields `reason_code` and `screen_flags` SHALL be deprecated and never set; `ModerationReason reason = 5` and `repeated ScreenFlag flags = 6` SHALL carry the values. The comments SHALL state that `moderation` and `status` are server-owned (`moderation` is ignored on writes; `status` on `CreateListing`/`UpdateListing` is a request, DRAFT or publish, and every other value is ignored; an unset `status` on `UpdateListing` keeps the stored status and is not a DRAFT request), that `flags` is visible to admin only (the owner sees `reason` and `note` only), that `ListingChanged` events carry neither `note` nor `flags`, and that `note` is at most 500 characters.

#### Scenario: Trust contract: New listing statuses have fixed numbers
- **WHEN** the compiled `ListingStatus` enum is inspected
- **THEN** values 0 to 3 keep their names and numbers and `PENDING_REVIEW=4`, `BANNED=5`, `HELD=6` exist
- **VERIFIED BY**: Go descriptor test `contracts/platform/listing/v1/moderation_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: ModerationInfo fields are fixed
- **WHEN** the descriptor test reads `ModerationInfo` and `Listing`
- **THEN** `ModerationInfo` has exactly `reason_code=1`, `note=2`, `screen_flags=3` (repeated string), `decided_at=4` (Timestamp), `reason=5` (`ModerationReason`), `flags=6` (repeated `ScreenFlag`), and `Listing.moderation` is field 12 of type `ModerationInfo` with fields 1 to 11 unchanged
- **VERIFIED BY**: Go descriptor test `moderation_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Listing with moderation round-trips
- **WHEN** a `Listing` with status `LISTING_STATUS_HELD`, `moderation.reason=SELLER_ENFORCEMENT`, two `flags` and a `decided_at` is serialised and parsed
- **THEN** every field parses back equal, and a `Listing` serialised without field 12 parses with `moderation` unset
- **VERIFIED BY**: Go round-trip test `moderation_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Old readers skip the moderation field and tolerate new statuses
- **WHEN** bytes of a `Listing` with status 6 and field 12 set are parsed with a schema that knows only fields 1 to 11 and statuses 0 to 3
- **THEN** parsing succeeds, field 12 is skipped, and status 6 is kept as an unknown enum number without error
- **VERIFIED BY**: Go test `moderation_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Status is documented as server-owned
- **WHEN** a reader opens the comments of `Listing.status`, `Listing.moderation` and `ModerationInfo`
- **THEN** they state that `moderation` is ignored on writes, that a client `status` is only a request (DRAFT or publish) and an unset `status` on update keeps the stored status, that `flags` is admin only and the owner sees `reason` and `note` only, that `ListingChanged` carries no note and no flags, and the 500-character note limit
- **VERIFIED BY**: comment-text assertion in `moderation_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Missing server-owned note is caught
- **WHEN** the test's comment helper runs against a fixture `Listing.status` comment that lacks "server-owned"
- **THEN** the helper reports failure (the test expects it), proving a missing note is caught
- **VERIFIED BY**: comment-text assertion in `moderation_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Seller cannot set server-owned fields
- **WHEN** a reader opens the `CreateListing`, `UpdateListing` and `DeleteListing` comments
- **THEN** they state that a seller cannot set server-owned fields: a `status` other than DRAFT or publish and any `moderation` value are dropped (no error), so a seller cannot publish past the screen or undo a rejection; that a seller write or delete on a BANNED or HELD listing is FAILED_PRECONDITION; that a seller edit of a REJECTED listing moves it to PENDING_REVIEW, never to PUBLISHED; that a content edit of a PUBLISHED listing is re-screened and a flagged edit moves it to PENDING_REVIEW; that an admin writing their own listing follows the seller path (screen runs, still audited); and that a caller who is not the owner or an admin is denied the write (PERMISSION_DENIED)
- **VERIFIED BY**: comment-text assertion in `moderation_compat_test.go` (tasks 2.1)

### Requirement: ListingService moderation RPCs

`ListingService` SHALL gain `ModerateListing` and `ListModerationQueue` with `enum ModerationDecision { UNSPECIFIED=0, APPROVE=1, REJECT=2, BAN=3 }`, `ModerateListingRequest { listing_id=1, decision=2, reason_code=3 (deprecated, never read), note=4, reason=5 (`ModerationReason`) }`, `ModerateListingResponse { listing=1 }`, `ListModerationQueueRequest { page=1 }`, `ModerationQueueItem { listing=1, submitted_at=2 }`, `ListModerationQueueResponse { items=1, page=2 }`. The RPC comments SHALL document: both are admin-only (scope `admin`, UNAUTHENTICATED without a principal, PERMISSION_DENIED otherwise) and edge-routed; `ModerateListing` writes the audit event `listing.moderate` first and returns `UNAVAILABLE` with no change when the audit sink is down; `INVALID_ARGUMENT` for an empty `listing_id`, `decision` UNSPECIFIED, a missing `reason` on REJECT or BAN, a `reason` that is unknown or `SELLER_ENFORCEMENT`, or a `note` over 500 characters; `NOT_FOUND` for an unknown listing; `FAILED_PRECONDITION` when the transition is not allowed (APPROVE only from PENDING_REVIEW; REJECT and BAN from PENDING_REVIEW or PUBLISHED; any decision on DRAFT, HELD, REJECTED or BANNED, so a rejection or ban is never reversed by APPROVE); each status change emits `ListingChanged(UPDATED)` without the note or screen flags; `ListModerationQueue` returns PENDING_REVIEW listings oldest submission first, is a read and is not audited.

#### Scenario: Trust contract: Moderation RPCs exist on ListingService
- **WHEN** the compiled `ListingService` descriptor is inspected
- **THEN** every pre-existing RPC is unchanged and `ModerateListing` and `ListModerationQueue` exist with the request and response types above
- **VERIFIED BY**: Go descriptor test `moderation_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Moderation messages have fixed numbers
- **WHEN** the descriptor test reads the new messages and `ModerationDecision`
- **THEN** every field name, number and type equals the list above, the enum numbers are 0 to 3, and no other field exists
- **VERIFIED BY**: Go descriptor test `moderation_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Moderation request round-trips
- **WHEN** a `ModerateListingRequest` with decision `MODERATION_DECISION_BAN`, `reason=COUNTERFEIT` and a 500-character note is serialised and parsed
- **THEN** every field parses back equal
- **VERIFIED BY**: Go round-trip test `moderation_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Moderation authz and audit are documented
- **WHEN** a reader opens the comments of `ModerateListing` and `ListModerationQueue`
- **THEN** both state admin-only with UNAUTHENTICATED and PERMISSION_DENIED, `ModerateListing` states audit action `listing.moderate` first and `UNAVAILABLE` with no change when the sink is down, and `ListModerationQueue` states oldest first and not audited
- **VERIFIED BY**: comment-text assertion in `moderation_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Moderation errors and transitions are documented
- **WHEN** a reader opens the `ModerateListing` comment
- **THEN** it names INVALID_ARGUMENT (empty listing_id, UNSPECIFIED decision, missing or unknown reason, note over 500), NOT_FOUND, and FAILED_PRECONDITION with the allowed transitions (APPROVE from PENDING_REVIEW only, REJECT and BAN from PENDING_REVIEW or PUBLISHED, nothing from DRAFT, HELD, REJECTED or BANNED) and the `ListingChanged(UPDATED)` emission without note or screen flags
- **VERIFIED BY**: comment-text assertion in `moderation_compat_test.go` (tasks 2.1)

### Requirement: AIService.ScreenListing

`AIService` in `platform/ai/v1/ai.proto` SHALL gain `ScreenListing(ScreenListingRequest) returns (ScreenListingResponse)` with `ScreenListingRequest { listing_id=1, title=2, description=3, category_id=4 }`, `enum ScreenVerdict { UNSPECIFIED=0, ALLOW=1, REVIEW=2 }` and `ScreenListingResponse { verdict=1, labels=2 (repeated string, deprecated, never set), backend=3, reasons=4 (repeated `platform.listing.v1.ModerationReason`), unreadable=5 (bool) }`. The comment SHALL state that the RPC is internal (service principal with scope `ai.classify`, not routed by the gateway; a caller without that principal gets PERMISSION_DENIED and a call with no principal UNAUTHENTICATED), that `listing_id` is empty on create, that a successful response never has verdict UNSPECIFIED, that `backend` is `mock` or `llm_router`, that the `mock` backend returns ALLOW for text with no prohibited term, and that the caller treats an error or a timeout as REVIEW (fail safe). Existing RPCs and messages SHALL NOT change.

#### Scenario: Trust contract: ScreenListing exists on AIService
- **WHEN** the compiled `AIService` descriptor is inspected
- **THEN** the existing five RPCs are unchanged and `ScreenListing` exists with the request and response types above
- **VERIFIED BY**: Go descriptor test `contracts/platform/ai/v1/screen_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Screen messages have fixed numbers
- **WHEN** the descriptor test reads `ScreenListingRequest`, `ScreenListingResponse` and `ScreenVerdict`
- **THEN** field names, numbers and types and the enum numbers 0 to 2 equal the list above and no other field exists
- **VERIFIED BY**: Go descriptor test `screen_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Screen response round-trips
- **WHEN** a `ScreenListingResponse` with `SCREEN_VERDICT_REVIEW`, two `reasons`, `unreadable` and `backend=mock` is serialised and parsed, and a request with an empty `listing_id` and a 5,000-character description likewise
- **THEN** every field parses back equal, including the empty `listing_id`
- **VERIFIED BY**: Go round-trip test `screen_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: ScreenListing is documented as internal
- **WHEN** a reader opens the `ScreenListing` comment
- **THEN** it contains "scope ai.classify", states the gateway does not route it, PERMISSION_DENIED for other callers, UNAUTHENTICATED without a principal, the backend values `mock` and `llm_router`, that `mock` returns ALLOW for clean text, and that a caller treats an error or timeout as REVIEW
- **VERIFIED BY**: comment-text assertion in `screen_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Missing internal note is caught
- **WHEN** the helper runs against a fixture `ScreenListing` comment lacking "ai.classify"
- **THEN** the helper reports failure (the test expects it)
- **VERIFIED BY**: comment-text assertion in `screen_compat_test.go` (tasks 2.1)

### Requirement: Listing reports

`platform/engagement/v1/engagement.proto` SHALL gain `EngagementService.CreateReport`, `ListReports` and `ResolveReport`, `enum ReportTargetType { UNSPECIFIED=0, LISTING=1 }`, `enum ReportStatus { UNSPECIFIED=0, OPEN=1, ACTIONED=2, DISMISSED=3 }`, `Report { id=1, target_type=2, target_id=3, reason_code=4, note=5, reporter_id=6, status=7, created_at=8, resolved_at=9, resolution_note=10, reason=11 }`, `CreateReportRequest { target_type=1, target_id=2, reason_code=3, note=4, reason=5 }`, `CreateReportResponse { report=1 }`, `ListReportsRequest { status=1, target_id=2, page=3 }`, `ListReportsResponse { reports=1, page=2 }`, `ResolveReportRequest { report_id=1, status=2, resolution_note=3 }`, `ResolveReportResponse { report=1 }`. `reason_code` SHALL be deprecated and never read or set; `reason` is a `platform.listing.v1.ModerationReason`. Comments SHALL document: `CreateReport` needs a signed-in user (UNAUTHENTICATED for anonymous); `INVALID_ARGUMENT` for target type UNSPECIFIED, a `target_id` that is not a UUID, a `reason` other than `PROHIBITED_ITEM`, `COUNTERFEIT`, `SCAM`, `MISLEADING`, `INAPPROPRIATE` or `OTHER`, or a `note` over 500 characters; `FAILED_PRECONDITION` when the caller owns the listing; `RESOURCE_EXHAUSTED` when the caller already has 20 OPEN reports; idempotent per (reporter, target) while OPEN (returns the existing report); the target is not checked for existence; the reporter's identity is returned to the reporter and to admin only, never to the reported seller; `ListReports` and `ResolveReport` are admin-only, `ListReports` is oldest first and not audited, UNSPECIFIED status means all; `ResolveReport` writes audit action `report.resolve` first (`UNAVAILABLE`, no change when the sink is down), accepts only ACTIONED or DISMISSED (else INVALID_ARGUMENT), requires a `resolution_note` of 1 to 500 characters after trim, returns NOT_FOUND for an unknown report and FAILED_PRECONDITION for an already closed report.

#### Scenario: Trust contract: Report RPCs exist on EngagementService
- **WHEN** the compiled `EngagementService` descriptor is inspected
- **THEN** every pre-existing RPC is unchanged and `CreateReport`, `ListReports`, `ResolveReport` exist with the types above
- **VERIFIED BY**: Go descriptor test `contracts/platform/engagement/v1/trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Report messages have fixed numbers
- **WHEN** the descriptor test reads `Report`, the six request and response messages and the two enums
- **THEN** every field name, number and type and the enum numbers equal the lists above and no other field exists
- **VERIFIED BY**: Go descriptor test `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Report round-trips
- **WHEN** a `Report` with status ACTIONED, a 500-character note, `created_at` and `resolved_at` set is serialised and parsed, and a `CreateReportRequest` with an empty note likewise
- **THEN** every field parses back equal, including the empty note
- **VERIFIED BY**: Go round-trip test `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: CreateReport rules are documented
- **WHEN** a reader opens the `CreateReport` comment
- **THEN** it names UNAUTHENTICATED for anonymous, INVALID_ARGUMENT for each case above, FAILED_PRECONDITION for an own listing, RESOURCE_EXHAUSTED at 20 OPEN reports per reporter, idempotency per (reporter, target) while OPEN, no existence check, and the closed reason set of six codes
- **VERIFIED BY**: comment-text assertion in `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Report admin RPCs are documented
- **WHEN** a reader opens the `ListReports` and `ResolveReport` comments
- **THEN** both state admin-only, `ListReports` states oldest first and not audited, `ResolveReport` states audit `report.resolve` first with `UNAVAILABLE`, the ACTIONED or DISMISSED rule, the note length, NOT_FOUND and FAILED_PRECONDITION for a closed report
- **VERIFIED BY**: comment-text assertion in `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Reporter identity is documented as admin-only
- **WHEN** a reader opens the `Report.reporter_id` comment
- **THEN** it states that the id is returned to the reporter and to admin only, never to the reported seller
- **VERIFIED BY**: comment-text assertion in `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Missing audit-first note is caught
- **WHEN** the helper runs against a fixture `ResolveReport` comment lacking "report.resolve"
- **THEN** the helper reports failure (the test expects it)
- **VERIFIED BY**: comment-text assertion in `trust_compat_test.go` (tasks 2.1)
