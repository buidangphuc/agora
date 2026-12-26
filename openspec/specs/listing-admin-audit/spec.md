# listing-admin-audit Specification

## Purpose
Admin-scope updates and deletes of listings in `listing` are audited first, while the owner path stays unaudited and independent of `audit`.

## Requirements

### Requirement: Admin-scope update of a listing is audited first

`ListingService.UpdateListing` called by a caller holding the `admin` scope (whether or not that caller owns the listing) SHALL, after the listing is loaded and before it is changed, write one `audit` event with `actor_id` equal to the caller's verified principal id, `action` `listing.admin_update`, `target_type` `listing`, `target_id` the listing id and metadata `seller_id` (the stored owner) and `status` (the lowercase stored-form status string the update applies (`draft`, `published`, `rejected`, as `listing` stores it, see `statusPublished` in handler/listing.go); when the request carries `LISTING_STATUS_UNSPECIFIED` it is the listing's current stored status). The event SHALL be written by `listing` as service principal `service-listing` holding `audit.write`.

#### Scenario: Listing audit: Admin update writes one audit event
- **WHEN** an admin calls UpdateListing on an existing listing and changes its status to `rejected`
- **THEN** the RPC succeeds, the listing has status `rejected`, and `audit` holds exactly 1 event with the admin's user id as `actor_id`, `action` `listing.admin_update`, `target_type` `listing`, the listing id as `target_id`, and metadata `seller_id` = the owner id and `status` = `rejected`
- **VERIFIED BY**: `listing` `internal/rpc` `TestUpdateListingAdminWritesAuditBeforeChange`

#### Scenario: Listing audit: Update without a status records the stored status
- **WHEN** an admin calls UpdateListing with `listing.status` unspecified on a listing whose stored status is `published`
- **THEN** the audit event metadata `status` is `published`
- **VERIFIED BY**: `listing` `internal/rpc` `TestUpdateListingAdminAuditStatusFallsBackToStored`

#### Scenario: Listing audit: Audit is written before the change
- **WHEN** an admin calls UpdateListing and the audit write is recorded by a fake writer
- **THEN** the fake receives the audit call before the repository update is invoked and the event carries the stored owner id, not a request-supplied one
- **VERIFIED BY**: `listing` `internal/listing` `TestUpdateWithEventAuditPrecedesUpdate`

#### Scenario: Listing audit: Audit down refuses the admin update
- **WHEN** `audit` returns an error, and in a second case a deadline-exceeded, while an admin calls UpdateListing
- **THEN** each case returns `Unavailable`, the listing row is unchanged, and no `ListingChanged` outbox row is written
- **VERIFIED BY**: `listing` `internal/rpc` `TestUpdateListingAdminAuditDownUnavailableNoChange`

#### Scenario: Listing audit: Update failure after audit keeps the audit row
- **WHEN** the audit write succeeds and the repository update then fails with an internal error
- **THEN** the RPC returns `Internal` and the audit event already written is not retracted
- **VERIFIED BY**: `listing` `internal/listing` `TestUpdateWithEventRepoFailureAfterAudit`

#### Scenario: Listing audit: No audit upstream configured
- **WHEN** settings load with `ENV=local` and `UPSTREAM_AUDIT_ADDR` unset (everything else valid)
- **THEN** `Load` returns an error naming `UPSTREAM_AUDIT_ADDR`, so the service never starts without an audit upstream and no admin action can run unaudited
- **VERIFIED BY**: `listing` `internal/config` `TestUpstreamAddressesRequiredInEveryEnv`

#### Scenario: Listing audit: Unknown listing writes no audit event
- **WHEN** an admin calls UpdateListing with an id that does not exist
- **THEN** the RPC returns `NotFound` and the fake audit writer receives 0 calls
- **VERIFIED BY**: `listing` `internal/listing` `TestUpdateWithEventNotFoundNoAudit`

#### Scenario: Listing audit: Empty listing id writes no audit event
- **WHEN** an admin calls UpdateListing with an empty `listing.id`
- **THEN** the RPC returns `InvalidArgument` and the fake audit writer receives 0 calls
- **VERIFIED BY**: `listing` `internal/rpc` `TestUpdateListingEmptyIDNoAudit`

#### Scenario: Listing audit: Seller without admin scope cannot update another seller's listing
- **WHEN** a seller who does not own the listing and lacks the `admin` scope calls UpdateListing
- **THEN** the RPC returns `PermissionDenied`, the listing is unchanged, and the fake audit writer receives 0 calls
- **VERIFIED BY**: `listing` `internal/rpc` `TestUpdateListingNonOwnerNonAdminDeniedNoAudit`

#### Scenario: Listing audit: Caller without listing.write is denied before audit
- **WHEN** a caller lacking the `listing.write` scope calls UpdateListing
- **THEN** the RPC returns `PermissionDenied` and the fake audit writer receives 0 calls
- **VERIFIED BY**: `listing` `internal/rpc` `TestUpdateListingMissingScopeNoAudit`

### Requirement: Admin-scope delete of a listing is audited first

`ListingService.DeleteListing` called by a caller holding the `admin` scope (whether or not that caller owns the listing) SHALL, after the listing is loaded and before it is deleted, write one `audit` event with `actor_id` equal to the caller's verified principal id, `action` `listing.admin_delete`, `target_type` `listing`, `target_id` the listing id and metadata `seller_id` (the stored owner).

#### Scenario: Listing audit: Admin delete writes one audit event
- **WHEN** an admin calls DeleteListing on an existing listing
- **THEN** the RPC succeeds, GetListing returns `NotFound`, and `audit` holds exactly 1 event with `action` `listing.admin_delete`, `target_type` `listing`, the listing id as `target_id`, the admin's user id as `actor_id` and metadata `seller_id` = the owner id
- **VERIFIED BY**: `listing` `internal/rpc` `TestDeleteListingAdminWritesAuditBeforeChange`

#### Scenario: Listing audit: Audit down refuses the admin delete
- **WHEN** `audit` returns an error, and in a second case a deadline-exceeded, while an admin calls DeleteListing
- **THEN** each case returns `Unavailable`, the listing still exists, and no `ListingChanged` outbox row is written
- **VERIFIED BY**: `listing` `internal/rpc` `TestAdminDeleteAuditDownUnavailableNoChange`

#### Scenario: Listing audit: Delete failure after audit keeps the audit row
- **WHEN** the audit write succeeds and the repository delete then fails with an internal error
- **THEN** the RPC returns `Internal` and the audit event already written is not retracted
- **VERIFIED BY**: `listing` `internal/listing` `TestDeleteWithEventRepoFailureAfterAudit`

#### Scenario: Listing audit: Unknown listing on delete writes no audit event
- **WHEN** an admin calls DeleteListing with an id that does not exist
- **THEN** the RPC returns `NotFound` and the fake audit writer receives 0 calls
- **VERIFIED BY**: `listing` `internal/listing` `TestDeleteWithEventNotFoundNoAudit`

#### Scenario: Listing audit: Empty id on delete writes no audit event
- **WHEN** an admin calls DeleteListing with an empty `id`
- **THEN** the RPC returns `InvalidArgument` and the fake audit writer receives 0 calls
- **VERIFIED BY**: `listing` `internal/rpc` `TestDeleteListingEmptyIDNoAudit`

#### Scenario: Listing audit: Seller without admin scope cannot delete another seller's listing
- **WHEN** a seller who does not own the listing and lacks the `admin` scope calls DeleteListing
- **THEN** the RPC returns `PermissionDenied`, the listing still exists, and the fake audit writer receives 0 calls
- **VERIFIED BY**: `listing` `internal/rpc` `TestDeleteListingNonOwnerNonAdminDeniedNoAudit`

### Requirement: Non-admin owner path is unaudited and independent of audit

An update or delete by the caller whose id equals the listing's stored `seller_id` and who lacks the `admin` scope SHALL NOT call `audit`, SHALL behave exactly as before this change, and SHALL NOT be affected by `audit` availability.

#### Scenario: Listing audit: Owner update writes no audit event
- **WHEN** a seller without the `admin` scope updates their own listing while `audit` is reachable
- **THEN** the RPC succeeds and the fake audit writer receives 0 calls
- **VERIFIED BY**: `listing` `internal/rpc` `TestUpdateListingOwnerNoAudit`

#### Scenario: Listing audit: Owner update succeeds while audit is down
- **WHEN** a seller without the `admin` scope updates or deletes their own listing and `audit` is stopped
- **THEN** each RPC succeeds and the fake audit writer receives 0 calls
- **VERIFIED BY**: `listing` `internal/rpc` `TestOwnerUpdateIndependentOfAudit`

#### Scenario: Listing audit: Admin who owns the listing is audited
- **WHEN** a caller with the `admin` scope updates a listing whose stored `seller_id` equals the caller's id
- **THEN** the fake audit writer receives exactly 1 `listing.admin_update` call with `seller_id` equal to the caller's id
- **VERIFIED BY**: `listing` `internal/listing` `TestUpdateWithEventAdminOwnerIsAudited`

#### Scenario: Listing audit: Admin who owns the listing is refused while audit is down
- **WHEN** a caller with the `admin` scope deletes their own listing while the audit writer returns an error
- **THEN** the RPC returns `Unavailable` and the listing still exists
- **VERIFIED BY**: `listing` `internal/listing` `TestDeleteWithEventAdminOwnerAuditDownUnavailable`

#### Scenario: Listing audit: Non-owner without admin is refused and unaudited while audit is down
- **WHEN** a seller who does not own the listing and lacks the `admin` scope calls UpdateListing while `audit` is down
- **THEN** the RPC returns `PermissionDenied` (not `Unavailable`) and the listing is unchanged
- **VERIFIED BY**: `listing` `internal/rpc` `TestNonOwnerNonAdminDeniedNotUnavailable`

### Requirement: listing presents a service principal to audit

The `listing` audit writer SHALL call `WriteAuditEvent` through `auditx.Dial` with outgoing metadata `x-principal-id=service-listing`, `x-principal-type=service`, `x-principal-scopes=audit.write`, replacing any principal on the incoming context, SHALL bound each write by the SDK audit bound of 2 s (the earlier of that and the caller's deadline), and SHALL NOT retry. `UPSTREAM_CALL_TIMEOUT_SECONDS` SHALL NOT be read. `UPSTREAM_AUDIT_ADDR` SHALL be required in every `ENV` (an empty value refuses start-up naming the variable), so no nil writer and no unset-audit mode exists. Any write failure or timeout SHALL make the audited action fail closed with `Unavailable` and the message `audit trail unavailable`.

#### Scenario: Listing audit: Audit is called as the service principal
- **WHEN** the writer writes an event from a context carrying an admin user principal
- **THEN** the fake `audit` server receives `x-principal-id` `service-listing`, `x-principal-type` `service`, scopes `audit.write`, and the admin's id only in `actor_id`
- **VERIFIED BY**: `listing` `internal/audit` `TestAuditWriterUsesServicePrincipal`

#### Scenario: Listing audit: Slow audit is cut off at the timeout
- **WHEN** `audit` does not answer within 2 s (table cases: error response, deadline exceeded)
- **THEN** an error response returns `Unavailable` "audit trail unavailable" immediately, a deadline exceeded returns it within 2 s + 500 ms, and both make exactly 1 attempt
- **VERIFIED BY**: `listing` `internal/audit` `TestAuditGateTimeoutSingleAttempt`

#### Scenario: Listing audit: Caller principal is never forwarded
- **WHEN** a non-admin seller's context principal reaches the audit writer through any code path
- **THEN** the outgoing metadata never contains that seller's id or scopes
- **VERIFIED BY**: `listing` `internal/audit` `TestAuditWriterNeverForwardsCallerPrincipal`

#### Scenario: Listing audit: WriteAuditEvent is not reachable from the edge
- **WHEN** an anonymous or authenticated client calls `AuditService/WriteAuditEvent` through the gateway
- **THEN** the gateway returns 501 unimplemented, so a caller cannot forge an event
- **VERIFIED BY**: `gateway` `internal/edge` `TestInternalRPCsAreNotRoutedAtTheEdge` (existing, unchanged)

#### Scenario: Listing audit: Config exposes the audit address
- **WHEN** settings load with `UPSTREAM_AUDIT_ADDR` set, and again with it unset under `ENV=local`
- **THEN** the first has the address and the second returns an error naming `UPSTREAM_AUDIT_ADDR`; `.env.example` lists `UPSTREAM_AUDIT_ADDR` and no longer lists `UPSTREAM_CALL_TIMEOUT_SECONDS` (env drift gate passes)
- **VERIFIED BY**: `listing` `internal/config` `TestUpstreamAuditConfig`

#### Scenario: Listing audit: A request id reaches the audit call and the produced record
- **WHEN** an admin calls UpdateListing with inbound metadata `x-request-id` `req-42` and a `traceparent`, and the audit fake and the Kafka fake record what they receive
- **THEN** the audit call metadata carries `x-request-id` `req-42` and the same trace id, and the `ListingChanged` record relayed from the outbox row carries `x-request-id` `req-42` and a `traceparent` with the same trace id
- **VERIFIED BY**: `listing` `internal/app` `TestRequestIDAndTraceparentContinuity`

### Requirement: Admin listing audit is observable end to end

Through the gateway, an admin update and an admin delete of another seller's listing SHALL each produce one `audit` event queryable by `target_type` `listing` and the listing id, and SHALL be refused with the listing unchanged while `audit` is stopped.

#### Scenario: Listing audit: Admin update and delete are audited end to end
- **WHEN** an admin updates then deletes a seeded seller's listing through the gateway
- **THEN** `assert_one_event` finds, for `target_type` `listing` and that `target_id`, one event of each action, `listing.admin_update` and `listing.admin_delete`, each with the admin's user id as `actor_id` and `seller_id` = the seller's id
- **VERIFIED BY**: e2e `features/seller/listing_admin_audit.feature` "Listing audit: Admin update and delete are audited end to end"

#### Scenario: Listing audit: Owner update is not audited end to end
- **WHEN** the seller updates their own listing through the gateway
- **THEN** the update succeeds and `assert_no_event` finds none for that `target_id`
- **VERIFIED BY**: e2e `features/seller/listing_admin_audit.feature` "Listing audit: Admin update and delete are audited end to end"

#### Scenario: Listing audit: Admin edit is refused while audit is down end to end
- **WHEN** `audit` is stopped and an admin updates or deletes another seller's listing through the gateway
- **THEN** each call returns `unavailable` and GetListing still returns the original title, and after `audit` restarts `assert_no_event` finds none for that listing
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/listing_audit_test.go` `TestUpdateListingAdminAuditDownUnavailableNoChange`; `contexts/catalog/listing/internal/listing/listing_test.go` `TestDeleteWithEventAdminOwnerAuditDownUnavailable`

#### Scenario: Listing audit: Seller cannot edit another seller's listing end to end
- **WHEN** a seller without the `admin` scope updates another seller's listing through the gateway
- **THEN** the call returns `permission_denied`, the listing is unchanged, and `assert_no_event` finds none for that listing
- **VERIFIED BY**: `contexts/catalog/listing/internal/rpc/listing_audit_test.go` `TestUpdateListingNonOwnerNonAdminDeniedNoAudit`; `edge/gateway/internal/edge/sanitize_test.go` `TestUpstreamErrorMessagesAreSanitisedAtTheEdge`
