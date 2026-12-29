## ADDED Requirements

### Requirement: Upstream calls use the SDK clients and moderation fails closed

ai screening SHALL be called through `upstream.NewClient` with the service principal `service-listing`, type `service`, scope `ai.classify`, replacing any incoming principal, bounded by `UPSTREAM_AI_TIMEOUT_SECONDS` and by the inbound deadline minus 500 ms. An AI error or a timeout SHALL send the listing to `pending_review` (unchanged); an unset `UPSTREAM_AI_ADDR` is refused at start-up (no fallback). The audited action (`ModerateListing`) SHALL run through `auditx.Gate.Do`: the audit event (`listing.moderate`, target type `listing`, same metadata keys as before) SHALL be written before the change; on any write failure or timeout the RPC SHALL return `Unavailable` with message `audit trail unavailable`, the listing SHALL be unchanged and no outbox row SHALL be written; the message SHALL NOT contain the audit address or cause.

#### Scenario: Domain SDK: Screening calls present the service principal
- **WHEN** a seller publishes a listing and ai (fake) records the call metadata
- **THEN** the metadata has `x-principal-id` `service-listing`, `x-principal-type` `service`, `x-principal-scopes` `ai.classify` and nothing of the seller
- **VERIFIED BY**: `listing` `internal/screen` `TestScreenListingUsesServicePrincipal`

#### Scenario: Domain SDK: A hung ai is cut off at the bound
- **WHEN** ai does not answer within 300 ms with `UPSTREAM_AI_TIMEOUT_SECONDS=0.3`
- **THEN** the call returns `DeadlineExceeded` within 2 s and the publish falls back to `pending_review`
- **VERIFIED BY**: `listing` `internal/screen` `TestScreenListingTimeoutBounded`

#### Scenario: Domain SDK: A moderation decision is refused when audit is down
- **WHEN** `audit` returns an error and a member with `moderation.decide` approves, rejects and bans listings
- **THEN** each call returns `Unavailable`, the listings are unchanged and 0 outbox rows are added
- **VERIFIED BY**: `listing` `internal/rpc` `TestStaffModerationIsAuditedFirst`

#### Scenario: Domain SDK: The audit failure message hides the cause
- **WHEN** the audit write fails with an error text containing `10.0.0.9`
- **THEN** the returned message is exactly `audit trail unavailable`
- **VERIFIED BY**: `listing` `internal/rpc` `TestAuditFailureHidesCause`

#### Scenario: Domain SDK: An owner write does not touch audit
- **WHEN** a seller updates their own listing while `audit` is down
- **THEN** the RPC returns OK and the audit fake received 0 calls
- **VERIFIED BY**: `listing` `internal/rpc` `TestOwnerUpdateIndependentOfAudit`

## REMOVED Requirements

### Requirement: Upstream calls use the SDK clients and audited actions fail closed
**Reason**: The audited admin edit and delete of a listing are gone.
**Migration**: See "Upstream calls use the SDK clients and moderation fails closed".
