# trust-contract Specification

## Purpose
Proto contract for Q6 trust and enforcement: listing moderation, ScreenListing, account admin and UserStatusChanged, listing reports, return disputes and the audit action catalogue.

## Requirements

### Requirement: Listing moderation statuses and ModerationInfo

`ListingStatus` in `platform/listing/v1/listing.proto` SHALL gain `LISTING_STATUS_PENDING_REVIEW = 4`, `LISTING_STATUS_BANNED = 5` and `LISTING_STATUS_HELD = 6`; values 0-3 SHALL NOT change. `Listing` SHALL gain `ModerationInfo moderation = 12` with `ModerationInfo { reason_code = 1, note = 2, screen_flags = 3 (repeated string), decided_at = 4 (google.protobuf.Timestamp) }`. The text fields `reason_code` and `screen_flags` SHALL be deprecated and never set; `ModerationReason reason = 5` and `repeated ScreenFlag flags = 6` SHALL carry the values. The comments SHALL state that `moderation` and `status` are server-owned (`moderation` is ignored on writes; `status` on `CreateListing`/`UpdateListing` is a request, DRAFT or publish, and every other value is ignored; an unset `status` on `UpdateListing` keeps the stored status and is not a DRAFT request), that `flags` is visible to users with `moderation.view` and services only (the owner sees `reason` and `note` only), that `ListingChanged` events carry neither `note` nor `flags`, and that `note` is at most 500 characters.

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
- **THEN** they state that `moderation` is ignored on writes, that a client `status` is only a request (DRAFT or publish) and an unset `status` on update keeps the stored status, that `flags` is for `moderation.view` and services and the owner sees `reason` and `note` only, that `ListingChanged` carries no note and no flags, and the 500-character note limit
- **VERIFIED BY**: comment-text assertion in `moderation_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Missing server-owned note is caught
- **WHEN** the test's comment helper runs against a fixture `Listing.status` comment that lacks "server-owned"
- **THEN** the helper reports failure (the test expects it), proving a missing note is caught
- **VERIFIED BY**: comment-text assertion in `moderation_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Seller cannot set server-owned fields
- **WHEN** a reader opens the `CreateListing`, `UpdateListing` and `DeleteListing` comments
- **THEN** they state that a seller cannot set server-owned fields: a `status` other than DRAFT or publish and any `moderation` value are dropped (no error), so a seller cannot publish past the screen or undo a rejection; that a seller write or delete on a BANNED or HELD listing is FAILED_PRECONDITION; that a seller edit of a REJECTED listing moves it to PENDING_REVIEW, never to PUBLISHED; that a content edit of a PUBLISHED listing is re-screened and a flagged edit moves it to PENDING_REVIEW; that a moderator writing their own listing follows the seller path (screen runs, still audited); and that a caller who is not the owner or a moderator is denied the write (PERMISSION_DENIED)
- **VERIFIED BY**: comment-text assertion in `moderation_compat_test.go` (tasks 2.1)

### Requirement: ListingService moderation RPCs

`ListingService` SHALL gain `ModerateListing` and `ListModerationQueue` with `enum ModerationDecision { UNSPECIFIED=0, APPROVE=1, REJECT=2, BAN=3 }`, `ModerateListingRequest { listing_id=1, decision=2, reason_code=3 (deprecated, never read), note=4, reason=5 (`ModerationReason`) }`, `ModerateListingResponse { listing=1 }`, `ListModerationQueueRequest { page=1 }`, `ModerationQueueItem { listing=1, submitted_at=2 }`, `ListModerationQueueResponse { items=1, page=2 }`. The RPC comments SHALL document: `ModerateListing` needs the staff permission `moderation.decide` and `ListModerationQueue` `moderation.view` (UNAUTHENTICATED without a principal, PERMISSION_DENIED otherwise, the scope `admin` alone included), both are and edge-routed; `ModerateListing` writes the audit event `listing.moderate` first and returns `UNAVAILABLE` with no change when the audit sink is down; `INVALID_ARGUMENT` for an empty `listing_id`, `decision` UNSPECIFIED, a missing `reason` on REJECT or BAN, a `reason` that is unknown or `SELLER_ENFORCEMENT`, or a `note` over 500 characters; `NOT_FOUND` for an unknown listing; `FAILED_PRECONDITION` when the transition is not allowed (APPROVE only from PENDING_REVIEW; REJECT and BAN from PENDING_REVIEW or PUBLISHED; any decision on DRAFT, HELD, REJECTED or BANNED, so a rejection or ban is never reversed by APPROVE); each status change emits `ListingChanged(UPDATED)` without the note or screen flags; `ListModerationQueue` returns PENDING_REVIEW listings oldest submission first, is a read and is not audited.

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
- **THEN** they name `moderation.decide` and `moderation.view` with UNAUTHENTICATED and PERMISSION_DENIED, the scope admin alone included, `ModerateListing` states audit action `listing.moderate` first and `UNAVAILABLE` with no change when the sink is down, and `ListModerationQueue` states oldest first and not audited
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

### Requirement: AccountAdminService and UserStatusChanged

`platform/identity/v1/identity.proto` SHALL gain `service AccountAdminService { ListUsers; SetUserStatus }`, `enum UserStatus { UNSPECIFIED=0, ACTIVE=1, RESTRICTED=2, SUSPENDED=3, BANNED=4 }`, `AdminUser { id=1, roles=3, status=4, status_reason=5, status_until=6, created_at=7, display_name=8, login_hint=9 }` with `username=2` reserved, `ListUsersRequest { query=1, status=2, page=3 }`, `ListUsersResponse { users=1, page=2 }`, `SetUserStatusRequest { user_id=1, status=2, reason_code=3, note=4, until=5 }`, `SetUserStatusResponse { user=1, sessions_revoked=2 }` and `UserStatusChanged { user_id=1, status=2, previous_status=3, reason_code=4, until=5, changed_at=6 }`. Comments SHALL document: `ListUsers` needs a user with the staff permission `user.view` and `SetUserStatus` one with `user.set_status` (UNAUTHENTICATED, PERMISSION_DENIED), both edge-routed; `ListUsers` `query` is an exact id, phone number or confirmed email address, or a display name prefix, UNSPECIFIED status means all, and it is a read, not audited; `SetUserStatus` writes audit action `user.set_status` first and returns `UNAVAILABLE` with no change when the sink is down; `FAILED_PRECONDITION` for the caller's own id or an admin target; `INVALID_ARGUMENT` for status UNSPECIFIED, an empty or non-lower_snake_case or over-64-char `reason_code`, a `note` over 500 characters, `until` missing or not in the future for SUSPENDED, or `until` set for any other status; `NOT_FOUND` for an unknown user; every successful call emits one `UserStatusChanged`; a call setting RESTRICTED, SUSPENDED or BANNED (including re-setting the current status) revokes every session of the user and emits one `SessionRevoked` per session, while a call setting ACTIVE revokes none. `UserStatusChanged` SHALL be documented as published on `identity.events`, key = user id, envelope type `platform.identity.v1.UserStatusChanged`. The comments on `AuthService.Login` and `RefreshSession` SHALL state that a SUSPENDED or BANNED user gets `PERMISSION_DENIED` with one generic message that does not tell suspended from banned and does not reveal an end time; the `Login` comment SHALL state that a SUSPENDED user whose `until` has passed is lifted to ACTIVE at that login (`RefreshSession` never lifts); existing messages SHALL NOT change.

#### Scenario: Trust contract: AccountAdminService exists
- **WHEN** the compiled identity descriptor is inspected
- **THEN** `AccountAdminService` has exactly `ListUsers` and `SetUserStatus` with the types above, and the existing services keep their RPCs
- **VERIFIED BY**: Go descriptor test `contracts/platform/identity/v1/userstatus_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: User status messages have fixed numbers
- **WHEN** the descriptor test reads `AdminUser`, the four request and response messages, `UserStatusChanged` and `UserStatus`
- **THEN** every field name, number and type and the enum numbers 0 to 4 equal the lists above and no other field exists
- **VERIFIED BY**: Go descriptor test `userstatus_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: UserStatusChanged round-trips
- **WHEN** a `UserStatusChanged` with status SUSPENDED, previous ACTIVE, `reason_code=counterfeit_seller`, `until` and `changed_at` set is serialised and parsed, and a `SetUserStatusRequest` for BANNED with no `until` likewise
- **THEN** every field parses back equal and the unset `until` stays unset
- **VERIFIED BY**: Go round-trip test `userstatus_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Old readers tolerate unknown user status
- **WHEN** bytes of an `AdminUser` with status 4 are parsed with a schema that knows only statuses 0 to 2
- **THEN** parsing succeeds and status 4 is kept as an unknown enum number
- **VERIFIED BY**: Go test `userstatus_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: SetUserStatus authz, audit and errors are documented
- **WHEN** a reader opens the `SetUserStatus` comment
- **THEN** it states the staff permission `user.set_status`, audit `user.set_status` first with `UNAVAILABLE` and no change when the sink is down, FAILED_PRECONDITION for self or an admin target, INVALID_ARGUMENT for each case listed above, NOT_FOUND, one `UserStatusChanged` per call, and session revocation for RESTRICTED, SUSPENDED or BANNED (also when re-set) but none for ACTIVE
- **VERIFIED BY**: comment-text assertion in `userstatus_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: ListUsers is documented as a read
- **WHEN** a reader opens the `ListUsers` comment
- **THEN** it states the staff permission `user.view`, `query` as an exact id, phone number or confirmed email address, or a display name prefix, and that it is not audited
- **VERIFIED BY**: comment-text assertion in `userstatus_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Event and login refusal are documented
- **WHEN** a reader opens the `UserStatusChanged` comment and the `Login` and `RefreshSession` comments
- **THEN** the event comment names topic `identity.events`, key = user id and the envelope type, and both auth comments state PERMISSION_DENIED with one generic message for a SUSPENDED or BANNED user, and the `Login` comment states that an expired suspension is lifted at that login
- **VERIFIED BY**: comment-text assertion in `userstatus_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Non-admin callers are denied user administration
- **WHEN** a reader opens the `AccountAdminService` comment
- **THEN** it states which of `user.view`, `user.set_status`, `insight.view` and `staff.manage` each RPC needs, that a caller without it gets PERMISSION_DENIED and a caller without a principal gets UNAUTHENTICATED
- **VERIFIED BY**: comment-text assertion in `userstatus_compat_test.go` (tasks 2.1)

### Requirement: Listing reports

`platform/engagement/v1/engagement.proto` SHALL gain `EngagementService.CreateReport`, `ListReports` and `ResolveReport`, `enum ReportTargetType { UNSPECIFIED=0, LISTING=1 }`, `enum ReportStatus { UNSPECIFIED=0, OPEN=1, ACTIONED=2, DISMISSED=3 }`, `Report { id=1, target_type=2, target_id=3, reason_code=4, note=5, reporter_id=6, status=7, created_at=8, resolved_at=9, resolution_note=10, reason=11 }`, `CreateReportRequest { target_type=1, target_id=2, reason_code=3, note=4, reason=5 }`, `CreateReportResponse { report=1 }`, `ListReportsRequest { status=1, target_id=2, page=3 }`, `ListReportsResponse { reports=1, page=2 }`, `ResolveReportRequest { report_id=1, status=2, resolution_note=3 }`, `ResolveReportResponse { report=1 }`. `reason_code` SHALL be deprecated and never read or set; `reason` is a `platform.listing.v1.ModerationReason`. Comments SHALL document: `CreateReport` needs a signed-in user (UNAUTHENTICATED for anonymous); `INVALID_ARGUMENT` for target type UNSPECIFIED, a `target_id` that is not a UUID, a `reason` other than `PROHIBITED_ITEM`, `COUNTERFEIT`, `SCAM`, `MISLEADING`, `INAPPROPRIATE` or `OTHER`, or a `note` over 500 characters; `FAILED_PRECONDITION` when the caller owns the listing; `RESOURCE_EXHAUSTED` when the caller already has 20 OPEN reports; idempotent per (reporter, target) while OPEN (returns the existing report); the target is not checked for existence; the reporter's identity is returned to the reporter and to staff with `report.view` only, never to the reported seller; `ListReports` needs `report.view` and `ResolveReport` `report.decide`, `ListReports` is oldest first and not audited, UNSPECIFIED status means all; `ResolveReport` writes audit action `report.resolve` first (`UNAVAILABLE`, no change when the sink is down), accepts only ACTIONED or DISMISSED (else INVALID_ARGUMENT), requires a `resolution_note` of 1 to 500 characters after trim, returns NOT_FOUND for an unknown report and FAILED_PRECONDITION for an already closed report.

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
- **THEN** they state `report.view` and `report.decide`, `ListReports` states oldest first and not audited, `ResolveReport` states audit `report.resolve` first with `UNAVAILABLE`, the ACTIONED or DISMISSED rule, the note length, NOT_FOUND and FAILED_PRECONDITION for a closed report
- **VERIFIED BY**: comment-text assertion in `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Reporter identity is documented as admin-only
- **WHEN** a reader opens the `Report.reporter_id` comment
- **THEN** it states that the id is returned to the reporter and to staff with `report.view` only, never to the reported seller
- **VERIFIED BY**: comment-text assertion in `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Missing audit-first note is caught
- **WHEN** the helper runs against a fixture `ResolveReport` comment lacking "report.resolve"
- **THEN** the helper reports failure (the test expects it)
- **VERIFIED BY**: comment-text assertion in `trust_compat_test.go` (tasks 2.1)

### Requirement: Audit action catalogue lists the Q6 actions

The `WriteAuditEventRequest` comment in `platform/audit/v1/audit.proto` SHALL list 17 actions: the existing 13 plus `listing.moderate`, `user.set_status`, `report.resolve` and `return.dispute_refund`. No field, RPC or message changes.

#### Scenario: Trust contract: Catalogue lists the new actions
- **WHEN** the extended catalogue test reads the `WriteAuditEventRequest` comment
- **THEN** it contains all 17 action names and the heading says 17
- **VERIFIED BY**: Go test `contracts/platform/audit/v1/auditquery_roundtrip_test.go` (tasks 2.2)

#### Scenario: Trust contract: Audit wire is unchanged
- **WHEN** the existing wire-unchanged test runs
- **THEN** `WriteAuditEventRequest`, `QueryAuditLogRequest` and `AuditEvent` keep their field names, numbers and types
- **VERIFIED BY**: existing Go test `auditquery_roundtrip_test.go` (tasks 2.2)

#### Scenario: Trust contract: Catalogue test rejects a missing action
- **WHEN** the catalogue helper runs against a fixture comment that lists only the original 13 actions
- **THEN** the helper reports failure naming `listing.moderate` (the test expects it)
- **VERIFIED BY**: Go test `auditquery_roundtrip_test.go` (tasks 2.2)

### Requirement: Change is backward compatible

All edits SHALL be additive: `buf lint` and `buf breaking` (FILE) against the base pass, and `make contract-proto` generates the new RPCs, messages and enums in Go, Python, JVM and TypeScript.

#### Scenario: Trust contract: Change is backward compatible
- **WHEN** `buf lint` and `buf breaking` runs against the committed base
- **THEN** both pass with no finding
- **VERIFIED BY**: command run recorded in tasks 1.6 (`buf lint` and `buf breaking`)

#### Scenario: Trust contract: Wire-breaking edit is rejected
- **WHEN** a field of a touched message is renumbered in a scratch copy and `buf breaking` runs against the base
- **THEN** it fails and names the field
- **VERIFIED BY**: scratch-copy run of `buf breaking`, recorded in tasks 1.6

#### Scenario: Trust contract: New symbols in every generated language
- **WHEN** `make contract-proto` completes
- **THEN** the Go, Python, JVM and TypeScript outputs each expose `ModerateListing`, `ListModerationQueue`, `ScreenListing`, `AccountAdminService`, `UserStatusChanged`, `CreateReport`, `ListReports`, `ResolveReport`, `ListOrderDisputes`, `ListDisputes` and `DisputeChanged`
- **VERIFIED BY**: grep over `contracts/gen` outputs, recorded in tasks 2.3

### Requirement: Return disputes and their rulings

`engagement.proto` SHALL gain `enum DisputeRuling { UNSPECIFIED=0, BUYER_FAVOUR=1, SELLER_FAVOUR=2 }`; `CreateDisputeRequest.return_id = 5`; `Dispute.return_id = 11`, `Dispute.ruling = 12`, `Dispute.awarded_value = 13`, `Dispute.award_limit = 14`, `Dispute.award_fixed = 15` and `Dispute.version = 16` and `Dispute.reason_code = 17`; `CreateDisputeRequest.reason_code = 6`; `enum DisputeReason { UNSPECIFIED=0, NOT_RECEIVED=1, NOT_AS_DESCRIBED=2, DAMAGED=3, WRONG_ITEM=4, MISSING_ITEMS=5, COUNTERFEIT=6, REFUND_REFUSED=7, OTHER=8 }`; `ResolveDisputeRequest.ruling = 4` and `ResolveDisputeRequest.awarded_value = 5`; `EngagementService.ListOrderDisputes` with `ListOrderDisputesRequest { order_id=1 }` and `ListOrderDisputesResponse { disputes=1 }`; `EngagementService.ListDisputes` with `ListDisputesRequest { status=1, page=2, user_id=3 }` and `ListDisputesResponse { disputes=1, page=2 }`. `DisputeChanged` (`dispute-contract`) SHALL be the only event of a dispute; `DisputeResolved` SHALL NOT exist. Existing fields (`Dispute` 1-10, `CreateDisputeRequest` 1, 3 and 4, `ResolveDisputeRequest` 1-3) SHALL NOT change; `CreateDisputeRequest` SHALL reserve the number 2 and the name `defendant_id`. Comments SHALL document: `return_id` is required (INVALID_ARGUMENT without it); the claimant must be the order's buyer, and the defendant is the order's seller, whom `order` names; `FAILED_PRECONDITION` with reason DISPUTE_NOT_ALLOWED when `order` does not allow a dispute of the return now; `ALREADY_EXISTS` with reason DISPUTE_OPEN while another dispute on the same return is OPEN or INVESTIGATING; `NOT_FOUND` for an unknown return; `UNAVAILABLE` when `order` cannot be reached, after which a repeat is safe; the `ResolveDispute` state machine (OPEN to INVESTIGATING or REJECTED; INVESTIGATING to INVESTIGATING (note update), RESOLVED or REJECTED; every other transition FAILED_PRECONDITION, in particular OPEN to RESOLVED and any move out of RESOLVED or REJECTED), that `ruling` is required for RESOLVED, that `awarded_value` is 1 to `award_limit` with BUYER_FAVOUR, exactly `award_limit` when `award_fixed`, and 0 with everything else (INVALID_ARGUMENT with reason AWARD_INVALID otherwise), and that a `ruling` sent with any status other than RESOLVED is INVALID_ARGUMENT, the existing audit action `dispute.resolve` written first, and that exactly one `DisputeChanged` is emitted per change of status; `ListOrderDisputes` readable by the order's buyer, the order's seller or staff with `dispute.view` (PERMISSION_DENIED otherwise, INVALID_ARGUMENT for an empty `order_id`), newest first; that `GetDispute` and `ListOrderDisputes` leave `evidence_urls` and `resolution` empty for the seller, unless he holds `dispute.view`; `ListDisputes` for `dispute.view`, oldest first, UNSPECIFIED status means all, not audited.

#### Scenario: Trust contract: Dispute RPCs exist
- **WHEN** the compiled `EngagementService` descriptor is inspected
- **THEN** `ListOrderDisputes` and `ListDisputes` exist with the types above and `CreateDispute`, `GetDispute`, `ResolveDispute` are unchanged
- **VERIFIED BY**: Go descriptor test `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Dispute fields have fixed numbers
- **WHEN** the descriptor test reads `Dispute`, `CreateDisputeRequest`, `ResolveDisputeRequest`, `DisputeRuling` and the list messages
- **THEN** `Dispute` has fields 1 to 10 unchanged plus `return_id=11`, `ruling=12`, `awarded_value=13`, `award_limit=14`, `award_fixed=15` `version=16` and `reason_code=17`; `CreateDisputeRequest` has 1, 3, 4, `return_id=5` and `reason_code=6`, and reserves 2; `ResolveDisputeRequest` has 1 to 3 plus `ruling=4` and `awarded_value=5`; the enum numbers are 0 to 2; the list messages match the list above
- **VERIFIED BY**: Go descriptor test `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Dispute with ruling round-trips
- **WHEN** a `Dispute` with `return_id`, status RESOLVED, ruling BUYER_FAVOUR and an award is serialised and parsed, and a `ResolveDisputeRequest` with ruling SELLER_FAVOUR likewise
- **THEN** every field parses back equal, and a `Dispute` serialised without fields 11 and 12 parses with empty `return_id` and ruling UNSPECIFIED
- **VERIFIED BY**: Go round-trip test `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Old readers skip the dispute additions
- **WHEN** bytes of a `Dispute` with fields 11 and 12 set are parsed with a schema that knows only fields 1 to 10
- **THEN** parsing succeeds and fields 11 and 12 are skipped
- **VERIFIED BY**: Go test `trust_compat_test.go` (tasks 2.1)

#### Scenario: Dispute removals: One event tells a dispute
- **WHEN** the descriptor test looks for `DisputeResolved`, `CreateDisputeRequest.defendant_id` and `OrderReturn.can_escalate`, and searches the code of `apps`, `contexts`, `edge`, `packages`, `e2e` and `tools/seed` for `DisputeResolved` and for the accessors of `can_escalate`
- **THEN** none exists in the contract, the numbers 2 and 10 and both field names are reserved, `DisputeChanged` exists, and a file that still names one fails the test with its line
- **VERIFIED BY**: `contracts/platform/order/v1/dispute_removal_contract_test.go` `TestTheOlderDisputeIsGone`

#### Scenario: Trust contract: Dispute escalation errors are documented
- **WHEN** a reader opens the `CreateDispute` comment
- **THEN** it names that `return_id` is required, FAILED_PRECONDITION with DISPUTE_NOT_ALLOWED, ALREADY_EXISTS with DISPUTE_OPEN while another dispute on the return is OPEN or INVESTIGATING, NOT_FOUND for an unknown return, UNAVAILABLE when `order` is unreachable, the claimant-is-buyer rule, and that the defendant comes from `order`
- **VERIFIED BY**: comment-text assertion in `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Dispute state machine is documented
- **WHEN** a reader opens the `ResolveDispute` comment
- **THEN** it lists the allowed transitions (including OPEN to REJECTED), states that OPEN to RESOLVED is FAILED_PRECONDITION, that `ruling` is required for RESOLVED (INVALID_ARGUMENT) and that a `ruling` with any other status is INVALID_ARGUMENT, the limits of `awarded_value`, audit `dispute.resolve` first, and one `DisputeChanged` per change of status
- **VERIFIED BY**: comment-text assertion in `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Dispute listing authz is documented
- **WHEN** a reader opens the `ListOrderDisputes` and `ListDisputes` comments
- **THEN** `ListOrderDisputes` states the order's buyer, the order's seller or staff with `dispute.view`, with PERMISSION_DENIED for others and newest first, and like `GetDispute` that the seller gets `evidence_urls` and `resolution` empty, and `ListDisputes` states `dispute.view`, oldest first and not audited
- **VERIFIED BY**: comment-text assertion in `trust_compat_test.go` (tasks 2.1)

#### Scenario: Trust contract: Non-party callers are denied dispute reads
- **WHEN** a reader opens the `ListOrderDisputes` and `ListDisputes` comments
- **THEN** they state that a caller who is neither the order's buyer, the order's seller nor a holder of `dispute.view` gets PERMISSION_DENIED on `ListOrderDisputes` and that a caller without `dispute.view` gets PERMISSION_DENIED on `ListDisputes`
- **VERIFIED BY**: comment-text assertion in `trust_compat_test.go` (tasks 2.1)
