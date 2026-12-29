## ADDED Requirements

### Requirement: Owner writes are unaudited and independent of audit

An update or delete by the caller whose id equals the listing's stored `seller_id` SHALL NOT call `audit`, whatever scopes the caller holds, and SHALL NOT be affected by `audit` availability. A caller who is not the owner SHALL get `PermissionDenied` without a call to `audit`.

#### Scenario: Listing audit: Owner update writes no audit event
- **WHEN** a seller updates their own listing while `audit` is reachable
- **THEN** the RPC succeeds and the fake audit writer receives 0 calls
- **VERIFIED BY**: `listing` `internal/rpc` `TestUpdateListingOwnerNoAudit`

#### Scenario: Listing audit: Owner update succeeds while audit is down
- **WHEN** a seller updates or deletes their own listing and `audit` is stopped
- **THEN** each RPC succeeds and the fake audit writer receives 0 calls
- **VERIFIED BY**: `listing` `internal/rpc` `TestOwnerUpdateIndependentOfAudit`

#### Scenario: Listing audit: Non-owner is refused and unaudited while audit is down
- **WHEN** a seller who does not own the listing calls UpdateListing while `audit` is down
- **THEN** the RPC returns `PermissionDenied` (not `Unavailable`) and the listing is unchanged
- **VERIFIED BY**: `listing` `internal/rpc` `TestNonOwnerNonAdminDeniedNotUnavailable`

## MODIFIED Requirements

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
- **WHEN** a member with `moderation.decide` calls ModerateListing with inbound metadata `x-request-id` `req-42` and a `traceparent`, and the audit fake and the Kafka fake record what they receive
- **THEN** the audit call metadata carries `x-request-id` `req-42` and the same trace id, and the `ListingChanged` record relayed from the outbox row carries `x-request-id` `req-42` and a `traceparent` with the same trace id
- **VERIFIED BY**: `listing` `internal/app` `TestRequestIDAndTraceparentContinuity`

## REMOVED Requirements

### Requirement: Admin-scope update of a listing is audited first
**Reason**: An admin can no longer edit or delete the listing of a seller, so nothing writes this entry.
**Migration**: Staff take a listing down with `ModerateListing`, audited as `listing.moderate`.

### Requirement: Admin-scope delete of a listing is audited first
**Reason**: An admin can no longer edit or delete the listing of a seller, so nothing writes this entry.
**Migration**: Staff take a listing down with `ModerateListing`, audited as `listing.moderate`.

### Requirement: Admin listing audit is observable end to end
**Reason**: An admin can no longer edit or delete the listing of a seller, so nothing writes this entry.
**Migration**: Staff take a listing down with `ModerateListing`, audited as `listing.moderate`.

### Requirement: Non-admin owner path is unaudited and independent of audit
**Reason**: There is no admin path to set it apart from.
**Migration**: See "Owner writes are unaudited and independent of audit".
